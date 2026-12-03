package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

type App struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	BundleID string `json:"bundleId"`
}

type Response struct {
	ID       string    `json:"id"`
	Body     string    `json:"body"`
	State    string    `json:"state"`
	Modified time.Time `json:"modified"`
}

type Review struct {
	ID        string    `json:"id"`
	AppID     string    `json:"appId"`
	Rating    int       `json:"rating"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Nickname  string    `json:"nickname"`
	Territory string    `json:"territory"`
	Created   time.Time `json:"created"`
	Response  *Response `json:"response,omitempty"`
}

type CountryRating struct {
	Country     string         `json:"country"`
	CountryName string         `json:"countryName"`
	Average     float64        `json:"averageRating"`
	Count       int            `json:"ratingCount"`
	Histogram   map[string]int `json:"histogram"`
}

type Ratings struct {
	Average      float64         `json:"averageRating"`
	TotalCount   int             `json:"totalCount"`
	CountryCount int             `json:"countryCount"`
	Histogram    map[string]int  `json:"histogram"`
	ByCountry    []CountryRating `json:"byCountry"`
}

const ascTimeout = 2 * time.Minute

var errASCTimeout = errors.New("timed out")

func runASC(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ascTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "asc", args...)
	// A killed asc can leave a child holding the output pipes, and Run would then wait forever.
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("asc %s: %w after %s", args[0], errASCTimeout, ascTimeout)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("asc %s: %s", args[0], msg)
	}
	return stdout.Bytes(), nil
}

func fetchApps() ([]App, error) {
	out, err := runASC("apps", "list", "--paginate")
	if err != nil {
		return nil, err
	}
	var raw struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				Name     string `json:"name"`
				BundleID string `json:"bundleId"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("asc apps: %w", err)
	}
	apps := make([]App, 0, len(raw.Data))
	for _, d := range raw.Data {
		apps = append(apps, App{ID: d.ID, Name: d.Attributes.Name, BundleID: d.Attributes.BundleID})
	}
	return apps, nil
}

type rawResponseAttrs struct {
	Body     string    `json:"responseBody"`
	State    string    `json:"state"`
	Modified time.Time `json:"lastModifiedDate"`
}

func fetchReviews(appID string) ([]Review, error) {
	out, err := runASC("reviews", "list", "--app", appID, "--paginate", "--limit", "200",
		"--include-response", "--sort", "-createdDate")
	if err != nil {
		return nil, err
	}
	var raw struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				Body      string    `json:"body"`
				Created   time.Time `json:"createdDate"`
				Rating    int       `json:"rating"`
				Nickname  string    `json:"reviewerNickname"`
				Territory string    `json:"territory"`
				Title     string    `json:"title"`
			} `json:"attributes"`
			Relationships struct {
				Response struct {
					Data *struct {
						ID string `json:"id"`
					} `json:"data"`
				} `json:"response"`
			} `json:"relationships"`
		} `json:"data"`
		Included []struct {
			Type       string           `json:"type"`
			ID         string           `json:"id"`
			Attributes rawResponseAttrs `json:"attributes"`
		} `json:"included"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("asc reviews: %w", err)
	}
	responses := map[string]rawResponseAttrs{}
	for _, inc := range raw.Included {
		if inc.Type == "customerReviewResponses" {
			responses[inc.ID] = inc.Attributes
		}
	}
	reviews := make([]Review, 0, len(raw.Data))
	for _, d := range raw.Data {
		a := d.Attributes
		r := Review{ID: d.ID, AppID: appID, Rating: a.Rating, Title: a.Title, Body: a.Body,
			Nickname: a.Nickname, Territory: a.Territory, Created: a.Created}
		if ref := d.Relationships.Response.Data; ref != nil {
			resp := responses[ref.ID]
			r.Response = &Response{ID: ref.ID, Body: resp.Body, State: resp.State, Modified: resp.Modified}
		}
		reviews = append(reviews, r)
	}
	return reviews, nil
}

func fetchRatings(appID string) (*Ratings, error) {
	out, err := runASC("reviews", "ratings", "--app", appID, "--all")
	if err != nil {
		return nil, err
	}
	var r Ratings
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, fmt.Errorf("asc ratings: %w", err)
	}
	sort.SliceStable(r.ByCountry, func(i, j int) bool { return r.ByCountry[i].Count > r.ByCountry[j].Count })
	return &r, nil
}

func sendResponse(reviewID, body string) (*Response, error) {
	out, err := runASC("reviews", "respond", "--review-id", reviewID, "--response", body)
	if errors.Is(err, errASCTimeout) {
		return nil, fmt.Errorf("%w; the response may still have been sent, press R to check", err)
	}
	if err != nil {
		return nil, err
	}
	var raw struct {
		Data struct {
			ID         string           `json:"id"`
			Attributes rawResponseAttrs `json:"attributes"`
		} `json:"data"`
	}
	resp := &Response{Body: body, State: "PENDING_PUBLISH", Modified: time.Now()}
	if json.Unmarshal(out, &raw) == nil && raw.Data.ID != "" {
		resp.ID = raw.Data.ID
		if raw.Data.Attributes.State != "" {
			resp.State = raw.Data.Attributes.State
		}
		if !raw.Data.Attributes.Modified.IsZero() {
			resp.Modified = raw.Data.Attributes.Modified
		}
	}
	return resp, nil
}
