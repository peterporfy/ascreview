package main

import (
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"
)

type demoApp struct {
	name    string
	reviews int
	// Share of five-star reviews, the rest spread over lower ratings.
	quality float64
}

var demoApps = []demoApp{
	{"Paper Lanterns", 64, 0.78},
	{"Tide Clock", 41, 0.66},
	{"Moss Garden", 33, 0.82},
	{"Orbit Notes", 27, 0.52},
	{"Kettle Timer", 18, 0.71},
	{"Fox & Compass", 12, 0.60},
	{"Slow Radio", 7, 0.45},
	{"Pocket Abacus", 3, 0.90},
	{"Night Ferry", 0, 0},
	{"Chalk Lines", 0, 0},
}

var demoText = map[int][][2]string{
	5: {
		{"Exactly what I wanted", "Clean, fast and no nonsense. I use it every single day and it has never let me down."},
		{"Love it", "Everything is where I expect it to be. Thank you for not filling it with ads."},
		{"Best in its category", "I tried five others before this one. Nothing else comes close, and the widget is lovely."},
		{"Worth every cent", "Bought the tip jar item just to say thanks. Please keep it this simple."},
		{"So relaxing", "I open it in the evening to wind down. The sounds and colours are beautiful."},
	},
	4: {
		{"Great, one wish", "Would be five stars with iCloud sync between my phone and tablet. Otherwise excellent."},
		{"Really good", "Does what it promises. The settings screen is a little hard to find, though."},
		{"Almost perfect", "Dark mode looks great. I would like a larger text option for the main screen."},
	},
	3: {
		{"Good idea, rough edges", "I like the concept but the last update moved things around and I keep tapping the wrong button."},
		{"It is fine", "Works, but I expected more options for the price. Maybe in a future version?"},
	},
	2: {
		{"Keeps logging me out", "Since the update I have to sign in again every morning. Please fix this, I liked it before."},
		{"Too many steps", "Simple things take four taps now. The old layout was much quicker."},
	},
	1: {
		{"Crashes on launch", "Opens, shows the logo, then closes. Reinstalling did not help. iPhone 15, latest iOS."},
		{"Lost my data", "After updating, everything I had saved was gone. Very disappointing."},
	},
}

var demoReplies = map[int][]string{
	5: {"Thank you, that made our day!", "Thanks so much for the kind words and the support.", "Thank you! More updates are on the way."},
	4: {"Thank you! Sync is on our list for the next release.", "Thanks for the feedback, we are working on exactly that."},
	3: {"Thanks for telling us. We are revisiting that layout in the next update."},
	2: {"Sorry about that. A fix is in review with Apple and should be out this week."},
	1: {"We are really sorry. Please write to support so we can look at this with you directly.", "Sorry for the trouble. This crash is fixed in the latest version."},
}

var demoNames = []string{"quietmorning", "Jun_P", "hollis.reads", "Marta K", "tinyrobot88", "Okonkwo", "sara_bikes", "DrWilde",
	"lemon.tree", "Anselm", "nightowl_22", "Priya", "bookish.cat", "T. Halloran", "mossy", "kiwi_pilot"}

var demoCountries = [][3]string{
	{"USA", "US", "United States"}, {"GBR", "GB", "United Kingdom"}, {"DEU", "DE", "Germany"}, {"JPN", "JP", "Japan"},
	{"CAN", "CA", "Canada"}, {"FRA", "FR", "France"}, {"AUS", "AU", "Australia"}, {"BRA", "BR", "Brazil"},
	{"SWE", "SE", "Sweden"}, {"KOR", "KR", "South Korea"}, {"NLD", "NL", "Netherlands"}, {"MEX", "MX", "Mexico"},
}

func demoRating(rng *rand.Rand, quality float64) int {
	if rng.Float64() < quality {
		return 5
	}
	return []int{4, 4, 4, 3, 3, 2, 1, 1}[rng.Intn(8)]
}

func (m *model) loadDemo() {
	// Fixed seed so every screenshot shows the same data.
	rng := rand.New(rand.NewSource(7))
	now := time.Now()
	for i, d := range demoApps {
		id := strconv.Itoa(1500000000 + i*7919)
		m.apps = append(m.apps, App{ID: id, Name: d.name, BundleID: fmt.Sprintf("com.example.app%d", i)})

		reviews := make([]Review, 0, d.reviews)
		for j := 0; j < d.reviews; j++ {
			rating := demoRating(rng, d.quality)
			text := demoText[rating][rng.Intn(len(demoText[rating]))]
			// Squaring skews reviews towards the recent past.
			age := time.Duration(rng.Float64()*rng.Float64()*900*24) * time.Hour
			created := now.Add(-age - time.Duration(rng.Intn(600))*time.Minute)
			r := Review{ID: fmt.Sprintf("%s-%d", id, j), AppID: id, Rating: rating, Title: text[0], Body: text[1],
				Nickname: demoNames[rng.Intn(len(demoNames))], Territory: demoCountries[rng.Intn(len(demoCountries))][0], Created: created}
			answered := rng.Float64() < 0.9
			if age < 12*24*time.Hour {
				answered = rng.Float64() < 0.35
			}
			if answered {
				replies := demoReplies[rating]
				r.Response = &Response{ID: r.ID + "-r", Body: replies[rng.Intn(len(replies))], State: "PUBLISHED",
					Modified: created.Add(time.Duration(6+rng.Intn(40)) * time.Hour)}
			}
			reviews = append(reviews, r)
		}
		sort.Slice(reviews, func(a, b int) bool { return reviews[a].Created.After(reviews[b].Created) })
		m.setReviews(id, reviews, now)

		if d.reviews == 0 {
			continue
		}
		rt := &Ratings{Histogram: map[string]int{}}
		sum := 0
		for _, c := range demoCountries {
			n := rng.Intn(d.reviews*6) / (1 + len(rt.ByCountry))
			if n == 0 {
				continue
			}
			csum := 0
			for k := 0; k < n; k++ {
				s := demoRating(rng, d.quality)
				rt.Histogram[strconv.Itoa(s)]++
				csum += s
			}
			rt.ByCountry = append(rt.ByCountry, CountryRating{Country: c[1], CountryName: c[2], Average: float64(csum) / float64(n), Count: n})
			rt.TotalCount += n
			sum += csum
		}
		if rt.TotalCount == 0 {
			continue
		}
		rt.Average = float64(sum) / float64(rt.TotalCount)
		rt.CountryCount = len(rt.ByCountry)
		sort.SliceStable(rt.ByCountry, func(a, b int) bool { return rt.ByCountry[a].Count > rt.ByCountry[b].Count })
		m.ratings[id] = rt
		m.ratingsAt[id] = now
	}
}

func demoSendCmd(reviewID, body string) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(600 * time.Millisecond)
		return sentMsg{reviewID: reviewID, resp: &Response{ID: reviewID + "-r", Body: body, State: "PENDING_PUBLISH", Modified: time.Now()}}
	}
}
