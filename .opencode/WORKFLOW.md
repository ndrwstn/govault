# GoVault fork workflow

## Remotes and branches

- `origin` = `git@github.com:ndrwstn/govault.git` — this fork, the only push target.
- `upstream` = `https://github.com/txchen/govault.git` — canonical parent repository, read-only; its push URL is set to `no_push` so accidental pushes fail. All outbound changes go there as pull requests.
- `master` mirrors `upstream/master` and tracks it. Do not commit on `master`.
- `dev` is the integration branch used locally and by the flake. Its published copy is `origin/dev`.
- `feat/<topic>` branches are made from updated `upstream/master` and integrated into `dev`.
- `pr/<topic>` branches are clean branches from `upstream/master` containing only the commits for one upstream pull request.

`remote.pushDefault` is `origin`, but pushes are intentional: publishing `dev` or a feature/PR branch goes to `origin` only.

## Syncing master from upstream

```sh
git fetch upstream
git switch master
git merge --ff-only upstream/master
```

`master` should only ever move forward to `upstream/master`. No local commits belong on `master`, and `master` is never pushed to `upstream`.

If upstream rewrites history and a fast-forward is impossible, verify there is no local work and that the trees match, then adopt upstream's history locally:

```sh
git switch master
git reset --hard upstream/master
```

Only if intentionally mirroring the fork's default branch may that be followed by an `origin`-only force-with-lease push; never push to `upstream`.

## Using dev

`dev` is an append-only integration branch for the flake. Keep merge commits on `dev`; do not rebase or force-push `dev` once it has been published, because its commits must retain stable SHAs.

Bring upstream changes into `dev`:

```sh
git fetch upstream
git switch dev
git merge --no-ff upstream/master
```

Publish local `dev` work when ready:

```sh
git push -u origin dev
```

The first push creates `origin/dev` and sets its upstream tracking. Subsequent updates use `git push origin dev`.

## Feature work

Start each feature branch from the latest upstream, not from `dev`:

```sh
git fetch upstream
git switch -c feat/<topic> upstream/master
```

Keep feature commits focused and independently reviewable. Push the feature branch to the fork and merge it into `dev` with a merge commit:

```sh
git push -u origin feat/<topic>
git switch dev
git merge --no-ff feat/<topic>
git push origin dev
```

## Upstream pull requests

Create a separate PR branch from `upstream/master` and cherry-pick only the commits intended for that PR:

```sh
git fetch upstream
git switch -c pr/<topic> upstream/master
git cherry-pick <commits...>
go test -count=1 ./...
git push -u origin pr/<topic>
```

Open the PR with base `txchen/govault:master` and head `ndrwstn:pr/<topic>`. `gh` is optional; the GitHub web UI can open the same PR.

PR branches must not include `dev`-only files such as `.opencode/`, unrelated local changes, or merge commits from `dev`. Upstream documentation (`README.md`, `docs/`) is canonical and stays unchanged unless a PR is intentionally updating it upstream.

## Validation

Run the relevant Go checks before committing or publishing:

```sh
go test -count=1 ./...
CGO_ENABLED=0 go build ./cmd/govault
```
