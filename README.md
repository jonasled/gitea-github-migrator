# Gitea to GitHub Repository Migration Tool

This tool migrates repositories from Gitea to GitHub. It supports:

- mirroring the git repository with full history
- migrating pull requests (including closed/merged ones)
- migrating pull request comments
- optionally renaming the trunk branch while migrating (for example `master` to `main`)

It currently does not migrate issues, wikis, or other primitives.

Both `gitea.com` and self-hosted Gitea are supported, as well as `github.com` and GitHub Enterprise.

## Usage

Example:

```bash
gitea-migrator \
  -github-user=mytokenuser \
  -gitea-project=mygiteaowner/myrepo \
  -github-repo=mygithubowner/myrepo \
  -migrate-pull-requests
```

CLI flags:

```text
  -delete-existing-repos
        whether existing repositories should be deleted before migrating
  -github-domain string
        specifies the GitHub domain to use (default "github.com")
  -github-repo string
        the GitHub repository to migrate to
  -github-user string
        specifies the GitHub user to use, who will author any migrated PRs (required)
  -gitea-domain string
        specifies the Gitea domain to use (default "gitea.com")
  -gitea-project string
        the Gitea repository to migrate
  -loop
        continue migrating until canceled
  -max-concurrency int
        how many projects to migrate in parallel (default 4)
  -migrate-pull-requests
        whether pull requests should be migrated
  -projects-csv string
        specifies the path to a CSV file describing projects to migrate (incompatible with -gitea-project and -github-repo)
  -rename-master-to-main
        rename master branch to main and update pull requests (incompatible with -rename-trunk-branch)
  -rename-trunk-branch string
        specifies the new trunk branch name (incompatible with -rename-master-to-main)
  -report
        report on primitives to be migrated instead of beginning migration
```

Environment variables:

- `GITEA_TOKEN` (required)
- `GITHUB_TOKEN` (required)
- `GITHUB_USER` (optional if `-github-user` is set)

## CSV input

When using `-projects-csv`, each row must be:

```csv
gitea-owner/gitea-repo,github-org-or-user/github-repo
```

## Notes

- The destination GitHub repository is created as private if it does not exist.
- This tool force-pushes mirrored refs, so avoid running it after active development begins on GitHub.
- Migrated PRs/comments include Gitea IDs in markdown headers to support idempotent reruns.
- Source API support is implemented against the Gitea Swagger contract: `https://gitea.com/swagger.v1.json`.
