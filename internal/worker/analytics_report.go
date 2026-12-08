package worker

import (
	"errors"
	"sort"
	"time"
)

// Pseudonymous keys stay inside this aggregation boundary.
type viewingInterval struct {
	Account, Party string
	ContentID      string    `json:"contentId"`
	BillingClass   string    `json:"billingClass"`
	Certainty      string    `json:"certainty"`
	Start          time.Time `json:"startAt"`
	End            time.Time `json:"endAt"`
	DurationMS     int64     `json:"durationMs"`
	ChargedMS      int64     `json:"chargedMs"`
}
type viewingSummary struct {
	ConfirmedMS        int64  `json:"confirmedMs"`
	PremiumMS          int64  `json:"premiumMs"`
	SponsoredMS        int64  `json:"sponsoredMs"`
	ChargedMS          int64  `json:"chargedMs"`
	GroupMS            int64  `json:"groupMs"`
	UniqueViewers      int    `json:"uniqueViewers"`
	Parties            int    `json:"parties"`
	SimulatedPurchases uint64 `json:"simulatedPurchases"`
	PurchasingAccounts uint64 `json:"purchasingAccounts"`
	PartyCreations     uint64 `json:"partyCreations"`
}
type contentViewing struct {
	ContentID     string `json:"contentId"`
	ConfirmedMS   int64  `json:"confirmedMs"`
	PremiumMS     int64  `json:"premiumMs"`
	SponsoredMS   int64  `json:"sponsoredMs"`
	ChargedMS     int64  `json:"chargedMs"`
	GroupMS       int64  `json:"groupMs"`
	UniqueViewers int    `json:"uniqueViewers"`
	Parties       int    `json:"parties"`
}
type dailyViewing struct {
	Day         string `json:"day"`
	ConfirmedMS int64  `json:"confirmedMs"`
	ChargedMS   int64  `json:"chargedMs"`
}
type analyticsPipeline struct {
	PendingPublication   int64   `json:"pendingPublication"`
	PendingAnalytics     int64   `json:"pendingAnalytics"`
	OldestPendingSeconds float64 `json:"oldestPendingSeconds"`
	FailedPublication    int64   `json:"failedPublication"`
	DeadLetters          int64   `json:"deadLetters"`
}
type analyticsReport struct {
	Source        string            `json:"source"`
	Sandbox       bool              `json:"sandbox"`
	AsOf          time.Time         `json:"asOf"`
	Summary       viewingSummary    `json:"summary"`
	Content       []contentViewing  `json:"content"`
	Daily         []dailyViewing    `json:"daily"`
	Pipeline      analyticsPipeline `json:"pipeline"`
	IntervalCount int               `json:"intervalCount"`
	IntervalLimit int               `json:"intervalLimit"`
}
type viewingGroup struct{ party, content string }
type viewingEdge struct {
	at      int64
	account string
	delta   int
}

func aggregateViewing(intervals []viewingInterval) (analyticsReport, error) {
	report := analyticsReport{Source: "ClickHouse", Sandbox: true, Content: []contentViewing{}, Daily: []dailyViewing{}, IntervalLimit: analyticsIntervalLimit}
	accounts, parties := map[string]bool{}, map[string]bool{}
	content := map[string]*contentViewing{}
	contentAccounts, contentParties := map[string]map[string]bool{}, map[string]map[string]bool{}
	daily := map[string]*dailyViewing{}
	edges := map[viewingGroup][]viewingEdge{}
	for _, v := range intervals {
		if v.Certainty != "CONFIRMED" {
			continue
		}
		span := v.End.Sub(v.Start).Milliseconds()
		if v.Account == "" || v.Party == "" || v.ContentID == "" || v.Start.IsZero() || span <= 0 || span > int64((24*time.Hour)/time.Millisecond) || v.DurationMS != span ||
			v.ChargedMS < 0 || v.ChargedMS > span || (v.BillingClass != "PREMIUM" && v.BillingClass != "SPONSORED") || (v.BillingClass == "PREMIUM" && v.ChargedMS != 0) {
			return report, errors.New("invalid canonical viewing interval")
		}
		report.IntervalCount++
		accounts[v.Account], parties[v.Party] = true, true
		c := content[v.ContentID]
		if c == nil {
			c = &contentViewing{ContentID: v.ContentID}
			content[v.ContentID] = c
			contentAccounts[v.ContentID], contentParties[v.ContentID] = map[string]bool{}, map[string]bool{}
		}
		contentAccounts[v.ContentID][v.Account], contentParties[v.ContentID][v.Party] = true, true
		c.ConfirmedMS += span
		c.ChargedMS += v.ChargedMS
		report.Summary.ConfirmedMS += span
		report.Summary.ChargedMS += v.ChargedMS
		if v.BillingClass == "PREMIUM" {
			c.PremiumMS += span
			report.Summary.PremiumMS += span
		} else {
			c.SponsoredMS += span
			report.Summary.SponsoredMS += span
		}
		group := viewingGroup{v.Party, v.ContentID}
		edges[group] = append(edges[group], viewingEdge{v.Start.UnixNano(), v.Account, 1}, viewingEdge{v.End.UnixNano(), v.Account, -1})
		// Cumulative rounding conserves debit when an interval crosses UTC midnight.
		charged := int64(0)
		for start := v.Start.UTC(); start.Before(v.End); {
			next := time.Date(start.Year(), start.Month(), start.Day()+1, 0, 0, 0, 0, time.UTC)
			if next.After(v.End) {
				next = v.End
			}
			day := start.Format("2006-01-02")
			if daily[day] == nil {
				daily[day] = &dailyViewing{Day: day}
			}
			cumulative := v.ChargedMS * next.Sub(v.Start).Milliseconds() / span
			daily[day].ConfirmedMS += next.Sub(v.Start).Milliseconds() - start.Sub(v.Start).Milliseconds()
			daily[day].ChargedMS += cumulative - charged
			charged = cumulative
			start = next
		}
	}
	for group, points := range edges {
		sort.Slice(points, func(i, j int) bool { return points[i].at < points[j].at })
		active := map[string]int{}
		previous := points[0].at
		var overlap int64
		for i := 0; i < len(points); {
			at := points[i].at
			if len(active) >= 2 {
				overlap += at - previous
			}
			for i < len(points) && points[i].at == at {
				p := points[i]
				active[p.account] += p.delta
				if active[p.account] == 0 {
					delete(active, p.account)
				}
				i++
			}
			previous = at
		}
		overlapMS := overlap / int64(time.Millisecond)
		content[group.content].GroupMS += overlapMS
		report.Summary.GroupMS += overlapMS
	}
	report.Summary.UniqueViewers, report.Summary.Parties = len(accounts), len(parties)
	for id, c := range content {
		c.UniqueViewers, c.Parties = len(contentAccounts[id]), len(contentParties[id])
		report.Content = append(report.Content, *c)
	}
	sort.Slice(report.Content, func(i, j int) bool {
		if report.Content[i].ConfirmedMS == report.Content[j].ConfirmedMS {
			return report.Content[i].ContentID < report.Content[j].ContentID
		}
		return report.Content[i].ConfirmedMS > report.Content[j].ConfirmedMS
	})
	for _, d := range daily {
		report.Daily = append(report.Daily, *d)
	}
	sort.Slice(report.Daily, func(i, j int) bool { return report.Daily[i].Day < report.Daily[j].Day })
	return report, nil
}
