# Site, CI/CD and members area

GitHub (`CalmAfterReboot/bls-algo-lab`) is the source of truth. Every push is mirrored to GitLab
(`ferencz.mihai9/bls-algo-lab`), where `.gitlab-ci.yml` verifies, builds and deploys.

## What the pipeline does

| Stage | Job | What it proves |
|---|---|---|
| verify | `verify` | gofmt, vet (default and `adapters` builds), race tests, generated files current |
| verify | `vuln` | `govulncheck` on the core module, both builds |
| verify | `heavy` (x7) | each heavy module vets and tests |
| build | `site` | `make site` builds `public/`: story page, lab, Go to WASM playground |
| test | `e2e` | Playwright on desktop and phone widths, under the production CSP |
| deploy | `deploy` | `wrangler pages deploy` to Cloudflare Pages. `main` only, and only when the token is set |

## One-off setup (needs the owner)

1. GitLab: create a project access token (Maintainer, `write_repository`) and add it to GitHub as the repository secret `GITLAB_TOKEN`. Until then the mirror workflow does nothing and says so.
2. Cloudflare: create a Pages project named `bls-algo-lab` (direct upload), then an API token scoped to *Account > Cloudflare Pages > Edit* for this account only.
3. GitLab > Settings > CI/CD > Variables: `CLOUDFLARE_API_TOKEN` (masked, protected) and `CLOUDFLARE_ACCOUNT_ID`.
4. Cloudflare Pages > Custom domains: add `lab.bluelayersystems.com` (DNS record is created by Cloudflare if the zone is there).

## Members area (`/vip/`)

Today `/vip/` is a placeholder with no content. Login must be enforced at the edge, never in page JavaScript:
Cloudflare Zero Trust > Access > Applications > self-hosted, domain `lab.bluelayersystems.com`, path `vip/*`,
policy *Allow* for your email or an Entra ID group. Put the real content under `web/static/vip/` only after that policy exists and you have checked a logged-out browser gets the Access login page, not the page.

## Things to know

- `catalog/toys.json` assigns every algorithm a toy figure; the generator fails if one is missing.
- `cmd/wasmlab/samples.json` holds the playground starting inputs (single source for the page and the Go code).
- The story page is generated: edit `tools/gencat/story.html` or `toys.js`, then `make lab`.
