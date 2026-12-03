package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
)

type pane int

const (
	paneApps pane = iota
	paneReviews
	paneDetail
)

type mode int

const (
	modeNormal mode = iota
	modeSearch
	modeReply
	modeConfirm
	modeHelp
)

const (
	maxConcurrentFetches = 4
	// App Store Connect rejects longer developer responses.
	maxResponseChars = 5970
)

type options struct {
	offline bool
	demo    bool
	noMouse bool
	refresh bool
}

type model struct {
	opts options
	w, h int

	apps        []App
	reviews     map[string][]*Review
	reviewsAt   map[string]time.Time
	ratings     map[string]*Ratings
	ratingsAt   map[string]time.Time
	ratingsBusy map[string]bool
	errs        map[string]string

	queue     []string
	loading   map[string]bool
	inFlight  int
	syncTotal int
	syncDone  int
	appsBusy  bool

	focus     pane
	mode      mode
	stats     bool
	appCur    int
	appOff    int
	visible   []*Review
	revCur    int
	revOff    int
	detailOff int
	statsOff  int

	unansweredOnly bool
	stars          int
	query          string

	ta      textarea.Model
	replyTo *Review
	drafts  map[string]string
	sending bool
	sent    map[string]sentRecord

	fetchStarted map[string]time.Time

	status    string
	statusErr bool
	frame     int
	ticking   bool
}

type appsMsg struct {
	apps []App
	err  error
}

type reviewsMsg struct {
	appID   string
	reviews []Review
	err     error
}

type ratingsMsg struct {
	appID   string
	ratings *Ratings
	err     error
}

type sentMsg struct {
	reviewID string
	resp     *Response
	err      error
}

type tickMsg struct{}

type sentRecord struct {
	appID string
	resp  *Response
	at    time.Time
}

func newModel(opts options) *model {
	ta := textarea.New()
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	ta.CharLimit = maxResponseChars
	ta.Placeholder = "Write your response…"

	m := &model{
		opts:        opts,
		reviews:     map[string][]*Review{},
		reviewsAt:   map[string]time.Time{},
		ratings:     map[string]*Ratings{},
		ratingsAt:   map[string]time.Time{},
		ratingsBusy: map[string]bool{},
		errs:        map[string]string{},
		loading:     map[string]bool{},
		drafts:      map[string]string{},
		sent:        map[string]sentRecord{},

		fetchStarted: map[string]time.Time{},
		ta:           ta,
		focus:        paneApps,
	}

	var ac appsCache
	if opts.demo {
		m.loadDemo()
	} else if readCache("apps.json", &ac) {
		m.apps = ac.Apps
		for _, a := range m.apps {
			m.loadAppCache(a.ID)
		}
	}
	m.sortApps()
	m.refilter()
	return m
}

func (m *model) loadAppCache(id string) {
	var rc reviewsCache
	if readCache("reviews-"+id+".json", &rc) {
		m.setReviews(id, rc.Reviews, rc.FetchedAt)
	}
	var tc ratingsCache
	if readCache("ratings-"+id+".json", &tc) && tc.Ratings != nil {
		m.ratings[id] = tc.Ratings
		m.ratingsAt[id] = tc.FetchedAt
	}
}

func (m *model) setReviews(id string, reviews []Review, at time.Time) {
	ptrs := make([]*Review, len(reviews))
	for i := range reviews {
		ptrs[i] = &reviews[i]
	}
	m.reviews[id] = ptrs
	m.reviewsAt[id] = at
}

// A fetch that began before a send finished may not include that response yet,
// so put it back; a fetch that began afterwards is authoritative.
func (m *model) reapplySent(appID string) {
	for id, rec := range m.sent {
		if rec.appID != appID {
			continue
		}
		if !m.fetchStarted[appID].Before(rec.at) {
			delete(m.sent, id)
			continue
		}
		for _, r := range m.reviews[appID] {
			if r.ID == id {
				r.Response = rec.resp
			}
		}
	}
}

func (m *model) saveReviews(id string) {
	if m.opts.demo {
		return
	}
	out := make([]Review, len(m.reviews[id]))
	for i, r := range m.reviews[id] {
		out[i] = *r
	}
	if err := writeCache("reviews-"+id+".json", reviewsCache{FetchedAt: m.reviewsAt[id], Reviews: out}); err != nil {
		m.setStatus("cache: "+err.Error(), true)
	}
}

func (m *model) Init() tea.Cmd {
	if m.opts.offline {
		return nil
	}
	var ac appsCache
	readCache("apps.json", &ac)
	var cmds []tea.Cmd
	if m.opts.refresh || !fresh(ac.FetchedAt, appsTTL) {
		m.appsBusy = true
		cmds = append(cmds, fetchAppsCmd())
	}
	cmds = append(cmds, m.enqueueStale(m.opts.refresh))
	cmds = append(cmds, m.startTick())
	return tea.Batch(cmds...)
}

func fetchAppsCmd() tea.Cmd {
	return func() tea.Msg {
		apps, err := fetchApps()
		return appsMsg{apps, err}
	}
}

func fetchReviewsCmd(id string) tea.Cmd {
	return func() tea.Msg {
		reviews, err := fetchReviews(id)
		return reviewsMsg{id, reviews, err}
	}
}

func fetchRatingsCmd(id string) tea.Cmd {
	return func() tea.Msg {
		r, err := fetchRatings(id)
		return ratingsMsg{id, r, err}
	}
}

func sendResponseCmd(reviewID, body string) tea.Cmd {
	return func() tea.Msg {
		resp, err := sendResponse(reviewID, body)
		return sentMsg{reviewID, resp, err}
	}
}

func (m *model) busy() bool {
	if m.appsBusy || m.inFlight > 0 || m.sending {
		return true
	}
	for _, b := range m.ratingsBusy {
		if b {
			return true
		}
	}
	return false
}

func (m *model) startTick() tea.Cmd {
	if m.ticking || !m.busy() {
		return nil
	}
	m.ticking = true
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *model) enqueueStale(force bool) tea.Cmd {
	var ids []string
	for _, a := range m.apps {
		if force || !fresh(m.reviewsAt[a.ID], reviewsTTL) {
			ids = append(ids, a.ID)
		}
	}
	return m.enqueue(ids...)
}

func (m *model) enqueue(ids ...string) tea.Cmd {
	if m.opts.demo {
		m.setStatus("demo data: nothing to refetch", false)
		return nil
	}
	if m.opts.offline {
		m.setStatus("offline: showing cached data only", false)
		return nil
	}
	queued := map[string]bool{}
	for _, id := range m.queue {
		queued[id] = true
	}
	for _, id := range ids {
		if m.loading[id] || queued[id] {
			continue
		}
		m.queue = append(m.queue, id)
		m.syncTotal++
	}
	return m.pump()
}

func (m *model) pump() tea.Cmd {
	var cmds []tea.Cmd
	for m.inFlight < maxConcurrentFetches && len(m.queue) > 0 {
		id := m.queue[0]
		m.queue = m.queue[1:]
		m.loading[id] = true
		m.fetchStarted[id] = time.Now()
		m.inFlight++
		cmds = append(cmds, fetchReviewsCmd(id))
	}
	if m.inFlight == 0 && len(m.queue) == 0 {
		m.syncTotal, m.syncDone = 0, 0
	}
	cmds = append(cmds, m.startTick())
	return tea.Batch(cmds...)
}

func (m *model) ensureRatings(force bool) tea.Cmd {
	id := m.selectedAppID()
	if id == "" || m.opts.offline || m.ratingsBusy[id] {
		return nil
	}
	if !force && fresh(m.ratingsAt[id], ratingsTTL) {
		return nil
	}
	m.ratingsBusy[id] = true
	return tea.Batch(fetchRatingsCmd(id), m.startTick())
}

func (m *model) setStatus(s string, isErr bool) {
	m.status = s
	m.statusErr = isErr
}

func (m *model) selectedAppID() string {
	if m.appCur <= 0 || m.appCur > len(m.apps) {
		return ""
	}
	return m.apps[m.appCur-1].ID
}

func (m *model) appByID(id string) *App {
	for i := range m.apps {
		if m.apps[i].ID == id {
			return &m.apps[i]
		}
	}
	return nil
}

func (m *model) selectedReview() *Review {
	if m.revCur < 0 || m.revCur >= len(m.visible) {
		return nil
	}
	return m.visible[m.revCur]
}

// Unanswered reviews older than this no longer count as needing a reply. Zero counts all.
var unansweredWindow = 180 * 24 * time.Hour

func needsReply(r *Review) bool {
	if r.Response != nil {
		return false
	}
	return unansweredWindow <= 0 || time.Since(r.Created) < unansweredWindow
}

func unansweredCount(reviews []*Review) int {
	n := 0
	for _, r := range reviews {
		if needsReply(r) {
			n++
		}
	}
	return n
}

func (m *model) sortApps() {
	selected := m.selectedAppID()
	sort.SliceStable(m.apps, func(i, j int) bool {
		a, b := m.apps[i], m.apps[j]
		if la, lb := len(m.reviews[a.ID]), len(m.reviews[b.ID]); la != lb {
			return la > lb
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	if selected != "" {
		for i, a := range m.apps {
			if a.ID == selected {
				m.appCur = i + 1
			}
		}
	}
	if m.appCur > len(m.apps) {
		m.appCur = len(m.apps)
	}
}

func (m *model) refilter() {
	var keep string
	// Until the user has moved into the list, stay on the newest review while syncs land.
	if r := m.selectedReview(); r != nil && m.focus != paneApps {
		keep = r.ID
	}
	id := m.selectedAppID()
	q := strings.ToLower(m.query)
	m.visible = m.visible[:0]
	for _, a := range m.apps {
		if id != "" && a.ID != id {
			continue
		}
		for _, r := range m.reviews[a.ID] {
			if m.unansweredOnly && !needsReply(r) {
				continue
			}
			if m.stars != 0 && r.Rating != m.stars {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(r.Title+"\n"+r.Body+"\n"+r.Nickname+"\n"+r.Territory), q) {
				continue
			}
			m.visible = append(m.visible, r)
		}
	}
	sort.SliceStable(m.visible, func(i, j int) bool { return m.visible[i].Created.After(m.visible[j].Created) })
	m.revCur = 0
	for i, r := range m.visible {
		if r.ID == keep {
			m.revCur = i
		}
	}
	m.detailOff = 0
	m.clampScroll()
}

func clamp(v, lo, hi int) int {
	if v > hi {
		v = hi
	}
	if v < lo {
		v = lo
	}
	return v
}

func scrollTo(cur, off, height int) int {
	if height <= 0 {
		return 0
	}
	if cur < off {
		return cur
	}
	if cur >= off+height {
		return cur - height + 1
	}
	return off
}

func (m *model) clampScroll() {
	l := m.layout()
	m.appCur = clamp(m.appCur, 0, len(m.apps))
	m.appOff = scrollTo(m.appCur, m.appOff, l.bodyH-2)
	m.revCur = clamp(m.revCur, 0, max(0, len(m.visible)-1))
	m.revOff = scrollTo(m.revCur, m.revOff, l.listH-2)
}

type layout struct {
	sw, rw, bodyH, listH, detailH int
}

func (m *model) layout() layout {
	l := layout{bodyH: max(m.h-1, 6)}
	l.sw = 32
	if m.w < 100 {
		l.sw = 26
	}
	l.rw = max(m.w-l.sw, 20)
	l.listH = max(l.bodyH*45/100, 5)
	if m.mode == modeReply || m.mode == modeConfirm {
		l.listH = max(l.bodyH*30/100, 5)
	}
	l.detailH = max(l.bodyH-l.listH, 3)
	return l
}

func (m *model) resizeEditor() {
	l := m.layout()
	m.ta.SetWidth(max(l.rw-4, 10))
	m.ta.SetHeight(max(l.detailH-2-m.replyExcerptHeight(l)-2, 3))
}

func (m *model) replyExcerptHeight(l layout) int {
	return clamp((l.detailH-2)/3, 2, 8)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.resizeEditor()
		m.clampScroll()
		return m, nil

	case tickMsg:
		m.ticking = false
		m.frame++
		return m, m.startTick()

	case appsMsg:
		m.appsBusy = false
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
			return m, nil
		}
		selected := m.selectedAppID()
		m.apps = msg.apps
		if err := writeCache("apps.json", appsCache{FetchedAt: time.Now(), Apps: m.apps}); err != nil {
			m.setStatus("cache: "+err.Error(), true)
		}
		for _, a := range m.apps {
			if _, ok := m.reviewsAt[a.ID]; !ok {
				m.loadAppCache(a.ID)
			}
		}
		m.appCur = 0
		for i, a := range m.apps {
			if a.ID == selected {
				m.appCur = i + 1
			}
		}
		m.sortApps()
		m.refilter()
		return m, m.enqueueStale(false)

	case reviewsMsg:
		m.inFlight--
		m.syncDone++
		delete(m.loading, msg.appID)
		if msg.err != nil {
			m.errs[msg.appID] = msg.err.Error()
			m.setStatus(msg.err.Error(), true)
		} else {
			delete(m.errs, msg.appID)
			m.setReviews(msg.appID, msg.reviews, time.Now())
			m.reapplySent(msg.appID)
			m.saveReviews(msg.appID)
			m.sortApps()
			m.refilter()
		}
		return m, m.pump()

	case ratingsMsg:
		delete(m.ratingsBusy, msg.appID)
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
			return m, nil
		}
		m.ratings[msg.appID] = msg.ratings
		m.ratingsAt[msg.appID] = time.Now()
		if err := writeCache("ratings-"+msg.appID+".json", ratingsCache{FetchedAt: time.Now(), Ratings: msg.ratings}); err != nil {
			m.setStatus("cache: "+err.Error(), true)
		}
		return m, nil

	case sentMsg:
		m.sending = false
		if msg.err != nil {
			m.mode = modeReply
			m.setStatus(msg.err.Error(), true)
			return m, m.ta.Focus()
		}
		if m.replyTo != nil {
			// A refetch during the send replaces the review objects, so look it up again.
			for _, r := range m.reviews[m.replyTo.AppID] {
				if r.ID == msg.reviewID {
					r.Response = msg.resp
				}
			}
			m.sent[msg.reviewID] = sentRecord{m.replyTo.AppID, msg.resp, time.Now()}
			delete(m.drafts, msg.reviewID)
			m.saveReviews(m.replyTo.AppID)
		}
		m.mode = modeNormal
		m.replyTo = nil
		m.ta.Blur()
		m.setStatus("response sent, Apple publishes it after a short delay", false)
		if m.opts.demo {
			m.setStatus("demo: nothing was sent", false)
		}
		m.refilter()
		return m, nil

	case tea.MouseWheelMsg:
		return m, m.onWheel(msg)

	case tea.MouseClickMsg:
		return m, m.onClick(msg)

	case tea.KeyPressMsg:
		return m, m.onKey(msg)
	}

	if m.mode == modeReply && !m.sending {
		var cmd tea.Cmd
		m.ta, cmd = m.ta.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *model) onKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	if key == "ctrl+c" {
		return tea.Quit
	}

	switch m.mode {
	case modeHelp:
		m.mode = modeNormal
		return nil
	case modeSearch:
		return m.onSearchKey(msg)
	case modeReply:
		return m.onReplyKey(msg)
	case modeConfirm:
		switch key {
		case "y", "Y":
			body := strings.TrimSpace(m.ta.Value())
			m.sending = true
			m.mode = modeReply
			m.setStatus("", false)
			send := sendResponseCmd(m.replyTo.ID, body)
			if m.opts.demo {
				send = demoSendCmd(m.replyTo.ID, body)
			}
			return tea.Batch(send, m.startTick())
		default:
			m.mode = modeReply
		}
		return nil
	}

	m.setStatus("", false)
	switch key {
	case "q":
		return tea.Quit
	case "?":
		m.mode = modeHelp
	case "tab":
		m.focus = (m.focus + 1) % m.paneCount()
	case "shift+tab":
		m.focus = (m.focus + m.paneCount() - 1) % m.paneCount()
	case "h", "left":
		if m.focus > paneApps {
			m.focus--
		}
	case "l", "right", "enter":
		if int(m.focus) < int(m.paneCount())-1 {
			m.focus++
		}
	case "j", "down":
		return m.move(1)
	case "k", "up":
		return m.move(-1)
	case "ctrl+d", "pgdown":
		return m.move(m.pageSize())
	case "ctrl+u", "pgup":
		return m.move(-m.pageSize())
	case "g", "home":
		return m.move(-1 << 30)
	case "G", "end":
		return m.move(1 << 30)
	case "s":
		m.stats = !m.stats
		m.statsOff = 0
		if m.stats {
			if m.focus == paneDetail {
				m.focus = paneReviews
			}
			return m.ensureRatings(false)
		}
	case "u":
		m.unansweredOnly = !m.unansweredOnly
		m.refilter()
	case "0", "1", "2", "3", "4", "5":
		n := int(key[0] - '0')
		if m.stars == n {
			n = 0
		}
		m.stars = n
		m.refilter()
	case "/":
		m.mode = modeSearch
		m.stats = false
		m.focus = paneReviews
	case "esc":
		if m.query != "" || m.stars != 0 || m.unansweredOnly {
			m.query, m.stars, m.unansweredOnly = "", 0, false
			m.refilter()
		} else if m.stats {
			m.stats = false
		}
	case "n":
		m.nextUnanswered()
	case "r":
		return m.startReply()
	case "R":
		return m.refreshSelected()
	}
	return nil
}

// The ratings view is a single panel on the right, so it has one focus stop there.
func (m *model) paneCount() pane {
	if m.stats {
		return 2
	}
	return 3
}

func (m *model) pageSize() int {
	l := m.layout()
	if m.stats && m.focus != paneApps {
		return max(l.bodyH-3, 1)
	}
	switch m.focus {
	case paneApps:
		return max(l.bodyH-3, 1)
	case paneReviews:
		return max(l.listH-3, 1)
	}
	return max(l.detailH-3, 1)
}

func (m *model) move(d int) tea.Cmd {
	if m.stats && m.focus != paneApps {
		m.statsOff = clamp(m.statsOff+d, 0, 1<<20)
		return nil
	}
	switch m.focus {
	case paneApps:
		before := m.appCur
		m.appCur = clamp(m.appCur+d, 0, len(m.apps))
		if m.appCur != before {
			m.revCur, m.revOff, m.statsOff = 0, 0, 0
			m.refilter()
			if m.stats {
				return m.ensureRatings(false)
			}
		}
	case paneReviews:
		before := m.revCur
		m.revCur = clamp(m.revCur+d, 0, max(0, len(m.visible)-1))
		if m.revCur != before {
			m.detailOff = 0
		}
	case paneDetail:
		m.detailOff = clamp(m.detailOff+d, 0, 1<<20)
	}
	m.clampScroll()
	return nil
}

func (m *model) nextUnanswered() {
	n := len(m.visible)
	for i := 1; i <= n; i++ {
		j := (m.revCur + i) % n
		if needsReply(m.visible[j]) {
			m.revCur = j
			m.detailOff = 0
			m.stats = false
			m.focus = paneReviews
			m.clampScroll()
			return
		}
	}
	m.setStatus("no unanswered reviews in this list", false)
}

func (m *model) refreshSelected() tea.Cmd {
	id := m.selectedAppID()
	if id == "" {
		ids := make([]string, len(m.apps))
		for i, a := range m.apps {
			ids[i] = a.ID
		}
		m.appsBusy = !m.opts.offline
		if m.opts.offline {
			return m.enqueue(ids...)
		}
		return tea.Batch(fetchAppsCmd(), m.enqueue(ids...))
	}
	cmds := []tea.Cmd{m.enqueue(id)}
	if m.stats {
		cmds = append(cmds, m.ensureRatings(true))
	}
	return tea.Batch(cmds...)
}

func (m *model) startReply() tea.Cmd {
	r := m.selectedReview()
	if r == nil {
		return nil
	}
	if m.opts.offline && !m.opts.demo {
		m.setStatus("offline: cannot send responses", true)
		return nil
	}
	m.stats = false
	m.replyTo = r
	m.mode = modeReply
	m.focus = paneDetail
	text := m.drafts[r.ID]
	if text == "" && r.Response != nil {
		text = r.Response.Body
	}
	m.ta.SetValue(text)
	m.resizeEditor()
	m.clampScroll()
	return m.ta.Focus()
}

func (m *model) onReplyKey(msg tea.KeyPressMsg) tea.Cmd {
	if m.sending {
		return nil
	}
	switch msg.String() {
	case "esc":
		if text := m.ta.Value(); strings.TrimSpace(text) != "" {
			m.drafts[m.replyTo.ID] = text
			m.setStatus("draft kept for this session, press r to continue", false)
		} else {
			delete(m.drafts, m.replyTo.ID)
			m.setStatus("", false)
		}
		m.mode = modeNormal
		m.replyTo = nil
		m.ta.Blur()
		m.clampScroll()
		return nil
	case "ctrl+s":
		if strings.TrimSpace(m.ta.Value()) == "" {
			m.setStatus("response is empty", true)
			return nil
		}
		m.mode = modeConfirm
		return nil
	}
	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(msg)
	return cmd
}

func (m *model) onSearchKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "enter":
		m.mode = modeNormal
	case "esc":
		m.mode = modeNormal
		m.query = ""
		m.refilter()
	case "backspace":
		if m.query != "" {
			_, size := utf8.DecodeLastRuneInString(m.query)
			m.query = m.query[:len(m.query)-size]
			m.refilter()
		}
	default:
		if msg.Text != "" {
			m.query += msg.Text
			m.refilter()
		}
	}
	return nil
}

func (m *model) paneAt(x, y int) (pane, bool) {
	l := m.layout()
	if y >= l.bodyH {
		return 0, false
	}
	if x < l.sw {
		return paneApps, true
	}
	if m.mode == modeHelp {
		return 0, false
	}
	if m.stats {
		return paneReviews, true
	}
	if y < l.listH {
		return paneReviews, true
	}
	return paneDetail, true
}

func (m *model) onWheel(msg tea.MouseWheelMsg) tea.Cmd {
	if m.mode != modeNormal {
		return nil
	}
	p, ok := m.paneAt(msg.X, msg.Y)
	if !ok {
		return nil
	}
	d := 3
	if msg.Button == tea.MouseWheelUp {
		d = -3
	}
	if p != paneDetail && !(m.stats && p != paneApps) {
		d /= 3
	}
	prev := m.focus
	m.focus = p
	cmd := m.move(d)
	m.focus = prev
	return cmd
}

func (m *model) onClick(msg tea.MouseClickMsg) tea.Cmd {
	if m.mode != modeNormal || msg.Button != tea.MouseLeft {
		return nil
	}
	p, ok := m.paneAt(msg.X, msg.Y)
	if !ok {
		return nil
	}
	l := m.layout()
	m.focus = p
	switch p {
	case paneApps:
		if i := m.appOff + msg.Y - 1; msg.Y >= 1 && msg.Y < l.bodyH-1 && i <= len(m.apps) {
			return m.move(i - m.appCur)
		}
	case paneReviews:
		if m.stats {
			break
		}
		if i := m.revOff + msg.Y - 1; msg.Y >= 1 && msg.Y < l.listH-1 && i < len(m.visible) {
			return m.move(i - m.revCur)
		}
	}
	return nil
}

func (m *model) syncLabel() string {
	switch {
	case m.sending:
		return "sending response"
	case m.syncTotal > 0:
		return fmt.Sprintf("syncing reviews %d/%d", m.syncDone, m.syncTotal)
	case m.appsBusy:
		return "loading apps"
	case m.busy():
		return "loading ratings"
	}
	return ""
}
