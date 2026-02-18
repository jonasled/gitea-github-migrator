package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	giteasdk "code.gitea.io/sdk/gitea"
)

type giteaClient struct {
	client *giteasdk.Client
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

func newGiteaClient(domain, token string, httpClient *http.Client) (*giteaClient, error) {
	options := []giteasdk.ClientOption{giteasdk.SetToken(token)}
	if httpClient != nil {
		options = append(options, giteasdk.SetHTTPClient(httpClient))
	}
	client, err := giteasdk.NewClient(fmt.Sprintf("https://%s", domain), options...)
	if err != nil {
		return nil, err
	}
	return &giteaClient{client: client}, nil
}

func (c *giteaClient) getRepo(_ context.Context, owner, repo string) (*sourceProject, error) {
	repository, _, err := c.client.GetRepo(owner, repo)
	if err != nil {
		return nil, err
	}
	if repository == nil {
		return nil, fmt.Errorf("gitea returned nil repository for %s/%s", owner, repo)
	}

	result := &sourceProject{
		ID:                repository.ID,
		PathWithNamespace: repository.FullName,
		Description:       repository.Description,
		DefaultBranch:     repository.DefaultBranch,
		HTTPURLToRepo:     repository.CloneURL,
	}
	if result.PathWithNamespace == "" {
		result.PathWithNamespace = fmt.Sprintf("%s/%s", owner, repo)
	}
	return result, nil
}

func (c *giteaClient) listMergeRequests(_ context.Context, owner, repo string) ([]*sourceMergeRequest, error) {
	all := make([]*sourceMergeRequest, 0)
	page := 1
	limit := 100

	for {
		items, resp, err := c.client.ListRepoPullRequests(owner, repo, giteasdk.ListPullRequestsOptions{
			ListOptions: giteasdk.ListOptions{Page: page, PageSize: limit},
			State:       giteasdk.StateType("all"),
			Sort:        "oldest",
		})
		if err != nil {
			return nil, err
		}

		for _, pr := range items {
			if pr == nil {
				continue
			}
			state := string(pr.State)
			if pr.HasMerged {
				state = "merged"
			}

			source := &sourceMergeRequest{
				IID:         int(pr.Index),
				State:       state,
				Title:       pr.Title,
				Description: pr.Body,
				Draft:       pr.Draft,
				ClosedAt:    pr.Closed,
				MergedAt:    pr.Merged,
			}
			if pr.Created != nil {
				source.CreatedAt = *pr.Created
			}
			if pr.Head != nil {
				source.SourceBranch = pr.Head.Ref
			}
			if pr.Base != nil {
				source.TargetBranch = pr.Base.Ref
			}
			if pr.Poster != nil {
				source.Author = toSourceUser(pr.Poster)
			}
			all = append(all, source)
		}

		if resp == nil || resp.NextPage == 0 {
			break
		}
		page = resp.NextPage
	}

	return all, nil
}

func (c *giteaClient) listMergeRequestCommits(_ context.Context, owner, repo string, number int) ([]*sourceCommit, error) {
	all := make([]*sourceCommit, 0)
	page := 1
	limit := 100

	for {
		items, resp, err := c.client.ListPullRequestCommits(owner, repo, int64(number), giteasdk.ListPullRequestCommitsOptions{
			ListOptions: giteasdk.ListOptions{Page: page, PageSize: limit},
		})
		if err != nil {
			return nil, err
		}

		for _, commit := range items {
			if commit == nil || commit.CommitMeta == nil || commit.CommitMeta.SHA == "" {
				continue
			}
			sha := commit.CommitMeta.SHA
			shortID := sha
			if len(shortID) > 8 {
				shortID = shortID[:8]
			}
			all = append(all, &sourceCommit{ID: sha, ShortID: shortID})
		}

		if resp == nil || resp.NextPage == 0 {
			break
		}
		page = resp.NextPage
	}

	return all, nil
}

func (c *giteaClient) listMergeRequestComments(_ context.Context, owner, repo string, number int) ([]*sourceComment, error) {
	all := make([]*sourceComment, 0)
	page := 1
	limit := 100

	for {
		items, resp, err := c.client.ListIssueComments(owner, repo, int64(number), giteasdk.ListIssueCommentOptions{
			ListOptions: giteasdk.ListOptions{Page: page, PageSize: limit},
		})
		if err != nil {
			return nil, err
		}

		for _, comment := range items {
			if comment == nil {
				continue
			}
			source := &sourceComment{
				ID:        comment.ID,
				Body:      comment.Body,
				CreatedAt: comment.Created,
			}
			if comment.Poster != nil {
				source.Author = toSourceUser(comment.Poster)
			}
			all = append(all, source)
		}

		if resp == nil || resp.NextPage == 0 {
			break
		}
		page = resp.NextPage
	}

	return all, nil
}

func (c *giteaClient) listMergeRequestApprovers(_ context.Context, owner, repo string, number int) ([]string, error) {
	all := make([]string, 0)
	page := 1
	limit := 100

	for {
		reviews, resp, err := c.client.ListPullReviews(owner, repo, int64(number), giteasdk.ListPullReviewsOptions{
			ListOptions: giteasdk.ListOptions{Page: page, PageSize: limit},
		})
		if err != nil {
			return nil, err
		}

		for _, review := range reviews {
			if review == nil || review.Reviewer == nil || review.State != giteasdk.ReviewStateApproved {
				continue
			}
			user := toSourceUser(review.Reviewer)
			name := user.Name
			if user.WebsiteURL != "" {
				name = "@" + strings.TrimPrefix(strings.ToLower(user.WebsiteURL), "https://github.com/")
			}
			if name != "" {
				all = append(all, name)
			}
		}

		if resp == nil || resp.NextPage == 0 {
			break
		}
		page = resp.NextPage
	}

	return all, nil
}

func (c *giteaClient) getUser(_ context.Context, username string) (*sourceUser, error) {
	user, _, err := c.client.GetUserInfo(username)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, fmt.Errorf("gitea returned nil user for %s", username)
	}
	source := toSourceUser(user)
	return &source, nil
}

func (c *giteaClient) getAuthenticatedUser(_ context.Context) (*sourceUser, error) {
	user, _, err := c.client.GetMyUserInfo()
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, fmt.Errorf("gitea returned nil authenticated user")
	}
	source := toSourceUser(user)
	return &source, nil
}

func toSourceUser(u *giteasdk.User) sourceUser {
	username := u.UserName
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
