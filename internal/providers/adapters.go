package providers

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

func (r *Registry) lookup(ctx context.Context, k callKey) ([]Title, error) {
	if err := r.reserve(ctx, k.source.provider); err != nil {
		return nil, err
	}
	var items []Title
	var err error
	switch k.source.provider {
	case "tmdb":
		items, err = r.tmdb(ctx, k)
	case "openlibrary":
		items, err = r.openLibrary(ctx, k)
	case "igdb":
		items, err = r.igdb(ctx, k)
	default:
		return nil, ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	// Ignore malformed individual rows; preserve upstream relevance order.
	seen := map[string]bool{}
	result := make([]Title, 0, 5)
	for _, t := range items {
		switch k.source.provider {
		case "tmdb":
			t.SourceURL = "https://www.themoviedb.org/" + k.source.namespace + "/" + t.Reference.ExternalID
		case "openlibrary":
			t.SourceURL = "https://openlibrary.org/works/" + t.Reference.ExternalID
		}
		t.Title = strings.TrimSpace(t.Title)
		id := t.Reference.ExternalID
		if t.Title != "" && validID(k.source, id) && !seen[id] {
			result = append(result, t)
			seen[id] = true
		}
		if len(result) == 5 {
			break
		}
	}
	return result, nil
}

func (k callKey) title(id, name, creator string, year int) Title {
	return Title{Reference: Reference{k.source.provider, k.source.namespace, id}, Kind: k.source.kind, Title: name, Creator: creator, Year: year}
}

type film struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Name        string `json:"name"`
	ReleaseDate string `json:"release_date"`
	AirDate     string `json:"first_air_date"`
}

func (r *Registry) tmdb(ctx context.Context, k callKey) ([]Title, error) {
	root := "https://api.themoviedb.org/3/"
	headers := map[string]string{"Authorization": "Bearer " + r.tmdbToken}
	var rows []film
	if k.id != "" {
		var row film
		_, err := r.request(ctx, "GET", root+k.source.namespace+"/"+k.id, "", headers, "tmdb", &row)
		if err != nil {
			return nil, err
		}
		rows = []film{row}
	} else {
		var result struct {
			Results []film `json:"results"`
		}
		_, err := r.request(ctx, "GET", root+"search/"+k.source.namespace+"?query="+url.QueryEscape(k.search), "", headers, "tmdb", &result)
		if err != nil {
			return nil, err
		}
		rows = result.Results
	}
	out := make([]Title, 0, len(rows))
	for _, row := range rows {
		title, date := row.Title, row.ReleaseDate
		if k.source.kind == "series" {
			title, date = row.Name, row.AirDate
		}
		year := 0
		if parsed, err := time.Parse("2006-01-02", date); err == nil {
			year = parsed.Year()
		}
		out = append(out, k.title(strconv.FormatInt(row.ID, 10), title, "", year))
	}
	return out, nil
}

type bookSearch struct {
	Key     string   `json:"key"`
	Title   string   `json:"title"`
	Authors []string `json:"author_name"`
	Year    int      `json:"first_publish_year"`
}

func (r *Registry) openLibrary(ctx context.Context, k callKey) ([]Title, error) {
	// The key filter resolves the work with the same field projection as search;
	// lookups never collect edition records or ISBNs.
	params := url.Values{"fields": {"key,title,author_name,first_publish_year"}, "limit": {"5"}}
	if k.id != "" {
		params.Set("q", "key:/works/"+k.id)
	} else {
		params.Set("title", k.search)
	}
	var result struct {
		Docs []bookSearch `json:"docs"`
	}
	_, err := r.request(ctx, "GET", "https://openlibrary.org/search.json?"+params.Encode(), "", map[string]string{"User-Agent": r.userAgent}, "openlibrary", &result)
	if err != nil {
		return nil, err
	}
	rows := make([]Title, 0, len(result.Docs))
	for _, book := range result.Docs {
		id := strings.TrimPrefix(book.Key, "/works/")
		rows = append(rows, k.title(id, book.Title, strings.Join(book.Authors, ", "), book.Year))
	}
	return rows, nil
}

func (r *Registry) twitchToken(ctx context.Context) (string, error) {
	r.tokenMu.Lock()
	defer r.tokenMu.Unlock()
	if r.token != "" && time.Now().Add(30*time.Second).Before(r.expires) {
		return r.token, nil
	}
	params := url.Values{"client_id": {r.clientID}, "client_secret": {r.secret}, "grant_type": {"client_credentials"}}
	var response struct {
		Token   string `json:"access_token"`
		Expires int    `json:"expires_in"`
	}
	_, err := r.request(ctx, "POST", "https://id.twitch.tv/oauth2/token", params.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, "igdb", &response)
	if err != nil || response.Token == "" || response.Expires <= 0 {
		return "", ErrUnavailable
	}
	r.token = response.Token
	r.expires = time.Now().Add(time.Duration(response.Expires) * time.Second)
	return r.token, nil
}

func (r *Registry) igdb(ctx context.Context, k callKey) ([]Title, error) {
	token, err := r.twitchToken(ctx)
	if err != nil {
		return nil, err
	}
	clause := ""
	if k.id != "" {
		clause = "where id = " + k.id + ";"
	} else {
		q := strings.Map(func(c rune) rune {
			if unicode.IsControl(c) {
				return ' '
			}
			return c
		}, k.search)
		escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(q)
		clause = "search \"" + escaped + "\";"
	}
	body := clause + " fields name,url,first_release_date,platforms.name,involved_companies.developer,involved_companies.company.name; limit 5;"
	var games []struct {
		ID        int64  `json:"id"`
		Name      string `json:"name"`
		URL       string `json:"url"`
		Released  *int64 `json:"first_release_date"`
		Platforms []struct {
			Name string `json:"name"`
		} `json:"platforms"`
		Companies []struct {
			Developer bool `json:"developer"`
			Company   struct {
				Name string `json:"name"`
			} `json:"company"`
		} `json:"involved_companies"`
	}
	code, err := r.request(ctx, "POST", "https://api.igdb.com/v4/games", body, map[string]string{"Client-ID": r.clientID, "Authorization": "Bearer " + token, "Content-Type": "text/plain"}, "igdb", &games)
	if code == 401 {
		r.tokenMu.Lock()
		if r.token == token {
			r.token = ""
		}
		r.tokenMu.Unlock()
	}
	if err != nil {
		return nil, err
	}
	rows := make([]Title, 0, len(games))
	for _, g := range games {
		year := 0
		if g.Released != nil {
			year = time.Unix(*g.Released, 0).UTC().Year()
		}
		platforms := make([]string, 0, len(g.Platforms))
		for _, p := range g.Platforms {
			platforms = append(platforms, p.Name)
		}
		var developers []string
		for _, company := range g.Companies {
			if company.Developer && company.Company.Name != "" {
				developers = append(developers, company.Company.Name)
			}
		}
		title := k.title(strconv.FormatInt(g.ID, 10), g.Name, strings.Join(developers, ", "), year)
		title.Platform = strings.Join(platforms, ", ")
		if u, err := url.Parse(g.URL); err == nil && u.Scheme == "https" && u.Host == "www.igdb.com" && u.User == nil && strings.HasPrefix(u.Path, "/games/") {
			title.SourceURL = u.String()
		}
		rows = append(rows, title)
	}
	return rows, nil
}
