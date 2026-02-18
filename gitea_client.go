package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/hashicorp/go-cleanhttp"
)

const giteaAPIPrefix = "/api/v1"

type giteaClient struct {
	baseURL *url.URL
	token   string
	http    *http.Client
}

type sourceProject struct {
	ID                int64
	PathWithNamespace string
	Description       string
	DefaultBranch     string
	HTTPURLToRepo     string
}

type sourceUser struct {
	Username   string
	Name       string
	WebsiteURL string
}

type sourceMergeRequest struct {
	IID          int
	SourceBranch string
	TargetBranch string
	State        string
	Title        string
	Description  string
	Draft        bool
	Author       sourceUser
	CreatedAt    time.Time
	ClosedAt     *time.Time
	MergedAt     *time.Time
}

type sourceComment struct {
	ID        int64
	Body      string
	System    bool
	Author    sourceUser
	CreatedAt time.Time
}

type sourceCommit struct {
	ID      string
	ShortID string
}

type giteaRepoResponse struct {
	ID            int64      `json:"id"`
	Owner         *giteaUser `json:"owner"`
	Name          string     `json:"name"`
	FullName      string     `json:"full_name"`
	Description   string     `json:"description"`
	DefaultBranch string     `json:"default_branch"`
	CloneURL      string     `json:"clone_url"`
}

type giteaPRBranch struct {
	Ref string `json:"ref"`
}

type giteaPullRequest struct {
	Number    int64          `json:"number"`
	State     string         `json:"state"`
	Title     string         `json:"title"`
	Body      string         `json:"body"`
	Draft     bool           `json:"draft"`
	Head      *giteaPRBranch `json:"head"`
	Base      *giteaPRBranch `json:"base"`
	User      *giteaUser     `json:"user"`
	CreatedAt time.Time      `json:"created_at"`
	ClosedAt  *time.Time     `json:"closed_at"`
	MergedAt  *time.Time     `json:"merged_at"`
}

type giteaComment struct {
	ID        int64      `json:"id"`
	Body      string     `json:"body"`
	User      *giteaUser `json:"user"`
	CreatedAt time.Time  `json:"created_at"`
}

type giteaCommit struct {
	SHA string `json:"sha"`
}

type giteaReview struct {
	State string     `json:"state"`
	User  *giteaUser `json:"user"`
}

type giteaUser struct {
	ID       int64  `json:"id"`
	Login    string `json:"login"`
	UserName string `json:"username"`
	FullName string `json:"full_name"`
	Website  string `json:"website"`
}

func newGiteaClient(domain, token string, httpClient *http.Client) (*giteaClient, error) {
	baseURL, err := url.Parse(fmt.Sprintf("https://%s", domain))
	if err != nil {
		return nil, err
	}
	if httpClient == nil {
		httpClient = cleanhttp.DefaultPooledClient()
	}
	return &giteaClient{baseURL: baseURL, token: token, http: httpClient}, nil
}

func (c *giteaClient) getRepo(ctx context.Context, owner, repo string) (*sourceProject, error) {
	var payload giteaRepoResponse
	if err := c.get(ctx, fmt.Sprintf("/repos/%s/%s", owner, repo), nil, &payload); err != nil {
		return nil, err
	}

	result := &sourceProject{
		ID:                payload.ID,
		PathWithNamespace: payload.FullName,
		Description:       payload.Description,
		DefaultBranch:     payload.DefaultBranch,
		HTTPURLToRepo:     payload.CloneURL,
	}
	if result.PathWithNamespace == "" {
		result.PathWithNamespace = fmt.Sprintf("%s/%s", owner, repo)
	}
	return result, nil
}

func (c *giteaClient) listMergeRequests(ctx context.Context, owner, repo string) ([]*sourceMergeRequest, error) {
	all := make([]*sourceMergeRequest, 0)
	page := 1
	limit := 100
	for {
		var payload []giteaPullRequest
		query := map[string]string{
			"state": "all",
			"sort":  "oldest",
			"page":  fmt.Sprintf("%d", page),
			"limit": fmt.Sprintf("%d", limit),
		}
		if err := c.get(ctx, fmt.Sprintf("/repos/%s/%s/pulls", owner, repo), query, &payload); err != nil {
			return nil, err
		}

		for i := range payload {
			pr := payload[i]
			src := &sourceMergeRequest{
				IID:         int(pr.Number),
				State:       pr.State,
				Title:       pr.Title,
				Description: pr.Body,
				Draft:       pr.Draft,
				CreatedAt:   pr.CreatedAt,
				ClosedAt:    pr.ClosedAt,
				MergedAt:    pr.MergedAt,
			}
			if pr.Head != nil {
				src.SourceBranch = pr.Head.Ref
			}
			if pr.Base != nil {
				src.TargetBranch = pr.Base.Ref
			}
			if pr.User != nil {
				src.Author = toSourceUser(pr.User)
			}
			all = append(all, src)
		}

		if len(payload) < limit {
			break
		}
		page++
	}
	return all, nil
}

func (c *giteaClient) listMergeRequestCommits(ctx context.Context, owner, repo string, number int) ([]*sourceCommit, error) {
	all := make([]*sourceCommit, 0)
	page := 1
	limit := 100
	for {
		var payload []giteaCommit
		query := map[string]string{
			"page":  fmt.Sprintf("%d", page),
			"limit": fmt.Sprintf("%d", limit),
		}
		if err := c.get(ctx, fmt.Sprintf("/repos/%s/%s/pulls/%d/commits", owner, repo, number), query, &payload); err != nil {
			return nil, err
		}

		for i := range payload {
			sha := payload[i].SHA
			if sha == "" {
				continue
			}
			shortID := sha
			if len(shortID) > 8 {
				shortID = shortID[:8]
			}
			all = append(all, &sourceCommit{ID: sha, ShortID: shortID})
		}

		if len(payload) < limit {
			break
		}
		page++
	}
	return all, nil
}

func (c *giteaClient) listMergeRequestComments(ctx context.Context, owner, repo string, number int) ([]*sourceComment, error) {
	all := make([]*sourceComment, 0)
	page := 1
	limit := 100
	for {
		var payload []giteaComment
		query := map[string]string{
			"page":  fmt.Sprintf("%d", page),
			"limit": fmt.Sprintf("%d", limit),
		}
		if err := c.get(ctx, fmt.Sprintf("/repos/%s/%s/issues/%d/comments", owner, repo, number), query, &payload); err != nil {
			return nil, err
		}

		for i := range payload {
			item := payload[i]
			comment := &sourceComment{
				ID:        item.ID,
				Body:      item.Body,
				CreatedAt: item.CreatedAt,
			}
			if item.User != nil {
				comment.Author = toSourceUser(item.User)
			}
			all = append(all, comment)
		}

		if len(payload) < limit {
			break
		}
		page++
	}
	return all, nil
}

func (c *giteaClient) listMergeRequestApprovers(ctx context.Context, owner, repo string, number int) ([]string, error) {
	all := make([]string, 0)
	page := 1
	limit := 100
	for {
		var payload []giteaReview
		query := map[string]string{
			"page":  fmt.Sprintf("%d", page),
			"limit": fmt.Sprintf("%d", limit),
		}
		if err := c.get(ctx, fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews", owner, repo, number), query, &payload); err != nil {
			return nil, err
		}

		for i := range payload {
			review := payload[i]
			if !strings.EqualFold(review.State, "APPROVED") || review.User == nil {
				continue
			}
			user := toSourceUser(review.User)
			name := user.Name
			if user.WebsiteURL != "" {
				name = "@" + strings.TrimPrefix(strings.ToLower(user.WebsiteURL), "https://github.com/")
			}
			if name != "" {
				all = append(all, name)
			}
		}

		if len(payload) < limit {
			break
		}
		page++
	}
	return all, nil
}

func (c *giteaClient) getUser(ctx context.Context, username string) (*sourceUser, error) {
	var payload giteaUser
	if err := c.get(ctx, fmt.Sprintf("/users/%s", username), nil, &payload); err != nil {
		return nil, err
	}
	user := toSourceUser(&payload)
	return &user, nil
}

func (c *giteaClient) getAuthenticatedUser(ctx context.Context) (*sourceUser, error) {
	var payload giteaUser
	if err := c.get(ctx, "/user", nil, &payload); err != nil {
		return nil, err
	}
	user := toSourceUser(&payload)
	return &user, nil
}

func toSourceUser(u *giteaUser) sourceUser {
	username := u.UserName
	if username == "" {
		username = u.Login
	}
	name := u.FullName
	if name == "" {
		name = username
	}
	return sourceUser{
		Username:   username,
		Name:       name,
		WebsiteURL: u.Website,
	}
}

func (c *giteaClient) get(ctx context.Context, p string, query map[string]string, out any) error {
	u := *c.baseURL
	u.Path = path.Join(c.baseURL.Path, giteaAPIPrefix, p)
	values := u.Query()
	for k, v := range query {
		values.Set(k, v)
	}
	u.RawQuery = values.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "token "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("gitea request failed: %s %s returned %d: %s", req.Method, req.URL.String(), resp.StatusCode, strings.TrimSpace(string(body)))
	}

	if out == nil {
		return nil
	}
	if err = json.NewDecoder(resp.Body).Decode(out); err != nil {
		return err
	}
	return nil
}
