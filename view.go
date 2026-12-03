package main

import (
	"fmt"
	"hash/fnv"
	"image/color"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Chrome uses the terminal's own ANSI palette so it follows the user's theme;
// only per-app colours are fixed.
var (
	cDim    = lipgloss.Color("8")
	cAccent = lipgloss.Color("6")
	cWarn   = lipgloss.Color("3")
	cBad    = lipgloss.Color("1")
	cGood   = lipgloss.Color("2")

	sDim    = lipgloss.NewStyle().Foreground(cDim)
	sAccent = lipgloss.NewStyle().Foreground(cAccent)
	sWarn   = lipgloss.NewStyle().Foreground(cWarn)
	sBad    = lipgloss.NewStyle().Foreground(cBad)
	sGood   = lipgloss.NewStyle().Foreground(cGood)
	sBold   = lipgloss.NewStyle().Bold(true)
	sKey    = lipgloss.NewStyle().Foreground(cAccent).Bold(true)

	appPalette = []color.Color{
		lipgloss.Color("#E06C75"), lipgloss.Color("#E5A84B"), lipgloss.Color("#98C379"),
		lipgloss.Color("#56B6C2"), lipgloss.Color("#61AFEF"), lipgloss.Color("#C678DD"),
		lipgloss.Color("#D19A66"), lipgloss.Color("#FF79C6"), lipgloss.Color("#4EC9B0"),
		lipgloss.Color("#7AA2F7"), lipgloss.Color("#BD93F9"), lipgloss.Color("#B5BD68"),
	}

	spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
)

func appColor(id string) color.Color {
	h := fnv.New32a()
	h.Write([]byte(id))
	return appPalette[h.Sum32()%uint32(len(appPalette))]
}

func ratingStyle(avg float64) lipgloss.Style {
	switch {
	case avg >= 3.5:
		return sGood
	case avg >= 2.5:
		return sWarn
	}
	return sBad
}

func stars(n int) string {
	n = clamp(n, 0, 5)
	return ratingStyle(float64(n)).Render(strings.Repeat("★", n)) + sDim.Render(strings.Repeat("☆", 5-n))
}

func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "…")
	if pad := w - lipgloss.Width(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func wrap(s string, w int) []string {
	if w <= 0 {
		return nil
	}
	return strings.Split(ansi.Wrap(strings.ReplaceAll(s, "\r", ""), w, " -"), "\n")
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	case d < 730*24*time.Hour:
		return fmt.Sprintf("%dmo ago", int(d.Hours()/24/30))
	}
	return fmt.Sprintf("%dy ago", int(d.Hours()/24/365))
}

func box(title, right string, lines []string, w, h int, focused bool) string {
	border := sDim
	titleStyle := sBold
	if focused {
		border = sAccent
		titleStyle = sAccent.Bold(true)
	}
	iw := w - 4
	title = ansi.Truncate(title, max(iw-2, 1), "…")
	right = ansi.Truncate(right, max(iw-2-lipgloss.Width(title)-3, 0), "…")
	fill := w - 2 - 3 - lipgloss.Width(title)
	top := border.Render("╭─ ") + titleStyle.Render(title) + " "
	if right != "" {
		fill -= lipgloss.Width(right) + 3
		top += border.Render(strings.Repeat("─", max(fill, 0))+" ") + sDim.Render(right) + border.Render(" ─╮")
	} else {
		top += border.Render(strings.Repeat("─", max(fill, 0)) + "╮")
	}
	var b strings.Builder
	b.WriteString(top)
	side := border.Render("│")
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		b.WriteString("\n" + side + " " + fit(line, iw) + " " + side)
	}
	b.WriteString("\n" + border.Render("╰"+strings.Repeat("─", w-2)+"╯"))
	return b.String()
}

func (m *model) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.WindowTitle = "ascreview"
	if !m.opts.noMouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	if m.w < 60 || m.h < 12 {
		v.Content = "Terminal too small for ascreview (need at least 60x12)."
		return v
	}
	l := m.layout()
	var right string
	switch {
	case m.mode == modeHelp:
		right = box("Help", "any key closes", m.helpLines(), l.rw, l.bodyH, true)
	case m.stats:
		right = m.statsPanel(l)
	default:
		right = lipgloss.JoinVertical(lipgloss.Left, m.reviewsPanel(l), m.detailPanel(l))
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, m.appsPanel(l), right)
	v.Content = body + "\n" + m.footer()
	return v
}

func (m *model) spinner() string {
	return sAccent.Render(spinnerFrames[m.frame%len(spinnerFrames)])
}

func (m *model) appsPanel(l layout) string {
	iw := l.sw - 4
	focused := m.focus == paneApps && m.mode == modeNormal
	total, unanswered := 0, 0
	for _, a := range m.apps {
		total += len(m.reviews[a.ID])
		unanswered += unansweredCount(m.reviews[a.ID])
	}

	row := func(selected bool, dot, name, count string) string {
		cursor := " "
		if selected {
			cursor = sAccent.Render("▌")
			name = sBold.Render(name)
		}
		nameW := iw - 4 - lipgloss.Width(count)
		return cursor + dot + " " + fit(name, nameW) + " " + count
	}
	countLabel := func(un, all int) string {
		if un > 0 {
			return sWarn.Render(strconv.Itoa(un)) + sDim.Render("/"+strconv.Itoa(all))
		}
		return sDim.Render(strconv.Itoa(all))
	}

	lines := []string{row(m.appCur == 0, sDim.Render("◆"), "All apps", countLabel(unanswered, total))}
	for i, a := range m.apps {
		reviews := m.reviews[a.ID]
		name := a.Name
		count := countLabel(unansweredCount(reviews), len(reviews))
		switch {
		case m.loading[a.ID]:
			count = m.spinner()
		case m.errs[a.ID] != "":
			count = sBad.Render("!")
		case len(reviews) == 0:
			name = sDim.Render(name)
			count = sDim.Render("·")
		}
		dot := lipgloss.NewStyle().Foreground(appColor(a.ID)).Render("●")
		lines = append(lines, row(m.appCur == i+1, dot, name, count))
	}
	if len(m.apps) == 0 {
		hint := "No apps cached yet."
		if m.appsBusy {
			hint = m.spinner() + " loading apps…"
		}
		lines = append(lines, "", sDim.Render(hint))
	}
	if m.appOff < len(lines) {
		lines = lines[m.appOff:]
	}
	return box("Apps", strconv.Itoa(len(m.apps)), lines, l.sw, l.bodyH, focused)
}

func (m *model) filterLabel() string {
	var parts []string
	if m.unansweredOnly {
		parts = append(parts, "unanswered")
	}
	if m.stars != 0 {
		parts = append(parts, fmt.Sprintf("%d★", m.stars))
	}
	if m.query != "" || m.mode == modeSearch {
		q := "/" + m.query
		if m.mode == modeSearch {
			q += "▏"
		}
		parts = append(parts, q)
	}
	return strings.Join(parts, " · ")
}

func (m *model) reviewsPanel(l layout) string {
	all := m.selectedAppID() == ""
	title := "Reviews · All apps"
	if a := m.appByID(m.selectedAppID()); a != nil {
		title = "Reviews · " + a.Name
	}
	if f := m.filterLabel(); f != "" {
		title += " · " + f
	}
	right := fmt.Sprintf("%d shown · %d unanswered", len(m.visible), unansweredCount(m.visible))

	var lines []string
	for i := m.revOff; i < len(m.visible) && len(lines) < l.listH-2; i++ {
		r := m.visible[i]
		cursor := " "
		if i == m.revCur {
			cursor = sAccent.Render("▌")
		}
		mark := sWarn.Render("●")
		if r.Response == nil && !needsReply(r) {
			mark = sDim.Render("○")
		} else if r.Response != nil {
			mark = sGood.Render("✓")
			if r.Response.State != "PUBLISHED" {
				mark = sDim.Render("◌")
			}
		}
		line := cursor + mark + " " + stars(r.Rating) + " " + sDim.Render(r.Created.Format("2006-01-02")) + " " + sDim.Render(fit(r.Territory, 3)) + " "
		if all {
			name := r.AppID
			if a := m.appByID(r.AppID); a != nil {
				name = a.Name
			}
			line += lipgloss.NewStyle().Foreground(appColor(r.AppID)).Render(fit(name, 16)) + " "
		}
		text := oneLine(r.Title)
		if i == m.revCur {
			text = sBold.Render(text)
		}
		line += text + sDim.Render("  "+oneLine(r.Body))
		lines = append(lines, line)
	}
	if len(m.visible) == 0 {
		msg := "No reviews."
		if m.filterLabel() != "" {
			msg = "No reviews match the filter. Press esc to clear it."
		} else if m.inFlight > 0 {
			msg = "Syncing reviews…"
		}
		lines = []string{"", sDim.Render(msg)}
	}
	return box(title, right, lines, l.rw, l.listH, m.focus == paneReviews && m.mode != modeReply && m.mode != modeConfirm)
}

func (m *model) reviewLines(r *Review, iw int) []string {
	name := r.AppID
	if a := m.appByID(r.AppID); a != nil {
		name = a.Name
	}
	lines := []string{
		lipgloss.NewStyle().Foreground(appColor(r.AppID)).Bold(true).Render(name) + "  " + stars(r.Rating),
	}
	for _, t := range wrap(oneLine(r.Title), iw) {
		lines = append(lines, sBold.Render(t))
	}
	lines = append(lines, sDim.Render(fmt.Sprintf("%s · %s · %s (%s)", r.Nickname, r.Territory, r.Created.Format("2006-01-02"), ago(r.Created))), "")
	lines = append(lines, wrap(r.Body, iw)...)
	return lines
}

func (m *model) detailPanel(l layout) string {
	iw := l.rw - 4
	ih := l.detailH - 2
	if m.mode == modeReply || m.mode == modeConfirm {
		return m.replyPanel(l)
	}
	r := m.selectedReview()
	if r == nil {
		return box("Review", "", nil, l.rw, l.detailH, m.focus == paneDetail)
	}
	lines := m.reviewLines(r, iw)
	lines = append(lines, "")
	if r.Response == nil && !needsReply(r) {
		lines = append(lines, sDim.Render(fmt.Sprintf("○ No response, older than %d days so not counted  press r to reply anyway", int(unansweredWindow.Hours()/24))))
	} else if r.Response == nil {
		lines = append(lines, sWarn.Render("● No response yet")+sDim.Render("  press r to reply"))
	} else {
		head := "Your response · " + strings.ToLower(strings.ReplaceAll(r.Response.State, "_", " "))
		if !r.Response.Modified.IsZero() {
			head += " · " + r.Response.Modified.Format("2006-01-02")
		}
		lines = append(lines, sGood.Render("✓ "+head))
		for _, t := range wrap(r.Response.Body, iw-2) {
			lines = append(lines, sDim.Render("│ ")+t)
		}
	}
	m.detailOff = clamp(m.detailOff, 0, max(0, len(lines)-ih))
	right := ""
	if len(lines) > ih {
		right = fmt.Sprintf("%d%%", (m.detailOff+ih)*100/len(lines))
	}
	return box("Review", right, lines[m.detailOff:], l.rw, l.detailH, m.focus == paneDetail)
}

func (m *model) replyPanel(l layout) string {
	iw := l.rw - 4
	r := m.replyTo
	excerpt := m.reviewLines(r, iw)
	eh := m.replyExcerptHeight(l)
	if len(excerpt) > eh {
		excerpt = append(excerpt[:eh-1], sDim.Render("…"))
	}
	for len(excerpt) < eh {
		excerpt = append(excerpt, "")
	}
	lines := append(excerpt, sDim.Render(strings.Repeat("─", iw)))
	lines = append(lines, strings.Split(m.ta.View(), "\n")...)

	n := len([]rune(m.ta.Value()))
	status := sDim.Render(fmt.Sprintf("%d/%d", n, maxResponseChars))
	switch {
	case m.sending:
		status = m.spinner() + " sending…"
	case m.mode == modeConfirm:
		status = sWarn.Bold(true).Render("Publish this response publicly on the App Store?") + "  " + sKey.Render("y") + " send  " + sKey.Render("n") + " keep editing"
	}
	for len(lines) < l.detailH-3 {
		lines = append(lines, "")
	}
	lines = append(lines[:l.detailH-3], status)
	title := "Reply to " + r.Nickname
	if r.Response != nil {
		title = "Edit response to " + r.Nickname
	}
	return box(title, "", lines, l.rw, l.detailH, true)
}

func bar(value, maxValue, width int, style lipgloss.Style) string {
	if maxValue <= 0 || width <= 0 {
		return strings.Repeat(" ", max(width, 0))
	}
	// Eighth-block resolution so small counts still show.
	eighths := value * width * 8 / maxValue
	if value > 0 && eighths == 0 {
		eighths = 1
	}
	full, rem := eighths/8, eighths%8
	s := strings.Repeat("█", full)
	if rem > 0 {
		s += string([]rune(" ▏▎▍▌▋▊▉")[rem])
	}
	return style.Render(s) + strings.Repeat(" ", max(width-lipgloss.Width(s), 0))
}

func histogramLines(title string, hist [6]int, width int) []string {
	maxV, total := 0, 0
	for s := 1; s <= 5; s++ {
		maxV = max(maxV, hist[s])
		total += hist[s]
	}
	lines := []string{sBold.Render(title)}
	bw := max(width-16, 4)
	for s := 5; s >= 1; s-- {
		pct := 0
		if total > 0 {
			pct = hist[s] * 100 / total
		}
		lines = append(lines, fmt.Sprintf("%d★ %s %s", s, bar(hist[s], maxV, bw, ratingStyle(float64(s))),
			sDim.Render(fmt.Sprintf("%4d %3d%%", hist[s], pct))))
	}
	return lines
}

func sideBySide(a, b []string, aw int) []string {
	var out []string
	for i := 0; i < max(len(a), len(b)); i++ {
		var x, y string
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		out = append(out, fit(x, aw)+"   "+y)
	}
	return out
}

func reviewHistogram(reviews []*Review) (hist [6]int, avg float64) {
	sum := 0
	for _, r := range reviews {
		if r.Rating >= 1 && r.Rating <= 5 {
			hist[r.Rating]++
			sum += r.Rating
		}
	}
	if len(reviews) > 0 {
		avg = float64(sum) / float64(len(reviews))
	}
	return hist, avg
}

func (m *model) scopeReviews() []*Review {
	id := m.selectedAppID()
	if id != "" {
		return m.reviews[id]
	}
	var all []*Review
	for _, a := range m.apps {
		all = append(all, m.reviews[a.ID]...)
	}
	return all
}

func (m *model) statsPanel(l layout) string {
	iw := l.rw - 4
	id := m.selectedAppID()
	reviews := m.scopeReviews()
	hist, avg := reviewHistogram(reviews)
	col := (iw - 3) / 2
	twoCols := iw >= 76

	title := "Ratings · All apps"
	var lines []string
	written := histogramLines(fmt.Sprintf("Reviews  %s %s", ratingStyle(avg).Render(fmt.Sprintf("%.2f", avg)),
		sDim.Render(fmt.Sprintf("· %d written, %d unanswered", len(reviews), unansweredCount(reviews)))), hist, min(col, 60))

	if id == "" {
		lines = append(lines, written...)
		lines = append(lines, "", sBold.Render("By app"))
		maxN := 0
		for _, a := range m.apps {
			maxN = max(maxN, len(m.reviews[a.ID]))
		}
		for _, a := range m.apps {
			rs := m.reviews[a.ID]
			if len(rs) == 0 {
				continue
			}
			_, aavg := reviewHistogram(rs)
			style := lipgloss.NewStyle().Foreground(appColor(a.ID))
			un := sDim.Render("  all answered")
			if n := unansweredCount(rs); n > 0 {
				un = sWarn.Render(fmt.Sprintf("  %d unanswered", n))
			}
			lines = append(lines, style.Render(fit(a.Name, 22))+" "+bar(len(rs), maxN, max(iw-62, 6), style)+
				sDim.Render(fmt.Sprintf(" %4d ", len(rs)))+ratingStyle(aavg).Render(fmt.Sprintf("%.2f★", aavg))+un)
		}
		lines = append(lines, "", sDim.Render("Store-wide star ratings are per app: select an app to see them."))
	} else {
		a := m.appByID(id)
		title = "Ratings · " + a.Name
		rt := m.ratings[id]
		var store []string
		switch {
		case rt != nil:
			var sh [6]int
			sum := 0
			for k, v := range rt.Histogram {
				if s, err := strconv.Atoi(k); err == nil && s >= 1 && s <= 5 {
					sh[s] = v
					sum += v
				}
			}
			store = histogramLines(fmt.Sprintf("App Store  %s %s", ratingStyle(rt.Average).Render(fmt.Sprintf("%.2f", rt.Average)),
				sDim.Render(fmt.Sprintf("· %d ratings, %d countries", rt.TotalCount, rt.CountryCount))), sh, min(col, 60))
			if sum < rt.TotalCount {
				store = append(store, sDim.Render(fmt.Sprintf("breakdown known for %d of %d ratings", sum, rt.TotalCount)))
			}
		case m.ratingsBusy[id]:
			store = []string{sBold.Render("App Store ratings"), m.spinner() + sDim.Render(" fetching ratings from every storefront…")}
		case m.opts.offline:
			store = []string{sBold.Render("App Store ratings"), sDim.Render("not cached (offline)")}
		default:
			store = []string{sBold.Render("App Store ratings"), sDim.Render("not loaded, press R to fetch")}
		}
		if twoCols {
			lines = append(lines, sideBySide(store, written, col)...)
		} else {
			lines = append(lines, store...)
			lines = append(lines, "")
			lines = append(lines, written...)
		}

		years := m.yearLines(reviews, iw)
		var countries []string
		if rt != nil && len(rt.ByCountry) > 0 {
			countries = []string{sBold.Render("By country")}
			maxC := rt.ByCountry[0].Count
			for _, c := range rt.ByCountry {
				countries = append(countries, fit(c.CountryName, 18)+" "+bar(c.Count, maxC, max(min(col, 60)-34, 4), sAccent)+
					sDim.Render(fmt.Sprintf(" %4d ", c.Count))+ratingStyle(c.Average).Render(fmt.Sprintf("%.2f★", c.Average)))
			}
		}
		lines = append(lines, "")
		if twoCols {
			lines = append(lines, sideBySide(countries, years, col)...)
		} else {
			lines = append(lines, years...)
			lines = append(lines, "")
			lines = append(lines, countries...)
		}
	}
	if id == "" {
		lines = append(lines, "")
		lines = append(lines, m.yearLines(reviews, iw)...)
	}
	right := ""
	if at := m.ratingsAt[id]; id != "" && !at.IsZero() {
		right = "fetched " + ago(at)
	}
	ih := l.bodyH - 2
	m.statsOff = clamp(m.statsOff, 0, max(0, len(lines)-ih))
	if len(lines) > ih {
		if right != "" {
			right += " · "
		}
		right += fmt.Sprintf("%d%%", (m.statsOff+ih)*100/len(lines))
	}
	return box(title, right, lines[m.statsOff:], l.rw, l.bodyH, m.focus != paneApps)
}

func (m *model) yearLines(reviews []*Review, iw int) []string {
	type agg struct{ n, sum, un int }
	byYear := map[int]*agg{}
	for _, r := range reviews {
		y := r.Created.Year()
		if byYear[y] == nil {
			byYear[y] = &agg{}
		}
		byYear[y].n++
		byYear[y].sum += r.Rating
		if needsReply(r) {
			byYear[y].un++
		}
	}
	var years []int
	maxN := 0
	for y, a := range byYear {
		years = append(years, y)
		maxN = max(maxN, a.n)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(years)))
	lines := []string{sBold.Render("Written reviews by year")}
	for _, y := range years {
		a := byYear[y]
		avg := float64(a.sum) / float64(a.n)
		un := ""
		if a.un > 0 {
			un = sWarn.Render(fmt.Sprintf("  %d unanswered", a.un))
		}
		lines = append(lines, fmt.Sprintf("%d %s%s%s%s", y, bar(a.n, maxN, clamp(iw/2-34, 4, 30), ratingStyle(avg)),
			sDim.Render(fmt.Sprintf(" %4d ", a.n)), ratingStyle(avg).Render(fmt.Sprintf("%.2f★", avg)), un))
	}
	if len(years) == 0 {
		lines = append(lines, sDim.Render("no written reviews"))
	}
	return lines
}

func (m *model) helpLines() []string {
	section := func(name string) string { return sBold.Render(name) }
	k := func(keys, desc string) string { return "  " + fit(sKey.Render(keys), 18) + desc }
	source := "Data comes from the asc CLI and is cached in " + cacheDir()
	if m.opts.demo {
		source = "Demo data: nothing is fetched, sent or cached."
	}
	return []string{
		section("Move"),
		k("j/k  ↑/↓", "move in the focused panel"),
		k("g/G", "first / last"),
		k("ctrl+d/ctrl+u", "page down / up"),
		k("tab  h/l", "switch panel (apps, reviews, review text, or the charts)"),
		"",
		section("Filter"),
		k("u", "only reviews still needing a reply (the ● ones)"),
		k("1-5", "only that star rating (same key again clears)"),
		k("/", "search title, text, nickname, territory"),
		k("n", "jump to the next unanswered review"),
		k("esc", "clear filters"),
		"",
		section("Act"),
		k("r", "reply to the selected review, or edit your response"),
		k("ctrl+s", "send the response (asks before publishing)"),
		k("s", "ratings charts: one app, or all apps compared"),
		k("R", "refetch the selected app (on All apps: everything)"),
		k("q", "quit"),
		"",
		section("Marks"),
		"  " + sWarn.Render("●") + " unanswered   " + sDim.Render("○") + " unanswered but too old to count   " + sGood.Render("✓") + " response published   " + sDim.Render("◌") + " response pending",
		"",
		sDim.Render(source),
	}
}

func (m *model) footer() string {
	hint := func(pairs ...string) string {
		var parts []string
		for i := 0; i+1 < len(pairs); i += 2 {
			parts = append(parts, sKey.Render(pairs[i])+" "+sDim.Render(pairs[i+1]))
		}
		return strings.Join(parts, sDim.Render("  "))
	}
	var left string
	switch m.mode {
	case modeSearch:
		left = hint("type", "to filter", "enter", "keep", "esc", "clear")
	case modeReply:
		left = hint("ctrl+s", "send", "esc", "close, keep draft")
	case modeConfirm:
		left = hint("y", "publish", "n", "keep editing")
	case modeHelp:
		left = hint("any key", "close help")
	default:
		switch {
		case m.stats && m.focus != paneApps:
			left = hint("j/k", "scroll", "h", "apps", "s", "back to reviews", "R", "refetch", "?", "help", "q", "quit")
		case m.stats:
			left = hint("j/k", "app", "l", "charts", "s", "back to reviews", "R", "refetch", "?", "help", "q", "quit")
		case m.focus == paneApps:
			left = hint("j/k", "app", "enter", "reviews", "s", "ratings", "u", "unanswered", "R", "refetch", "?", "help", "q", "quit")
		default:
			left = hint("r", "reply", "n", "next unanswered", "u", "unanswered", "1-5", "stars", "/", "search", "s", "ratings", "?", "help")
		}
	}
	right := ""
	switch {
	case m.status != "" && m.statusErr:
		right = sBad.Render(oneLine(m.status))
	case m.status != "":
		right = sDim.Render(m.status)
	case m.syncLabel() != "":
		right = m.spinner() + " " + sDim.Render(m.syncLabel())
	case m.opts.demo:
		right = sDim.Render("demo data")
	case m.opts.offline:
		right = sDim.Render("offline")
	}
	left = " " + left
	rw := max(m.w-lipgloss.Width(left)-3, 0)
	right = ansi.Truncate(right, rw, "…")
	gap := max(m.w-lipgloss.Width(left)-lipgloss.Width(right)-1, 1)
	return ansi.Truncate(left+strings.Repeat(" ", gap)+right, m.w, "")
}
