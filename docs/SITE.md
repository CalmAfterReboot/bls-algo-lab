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
| deploy | `deploy` | `wrangler deploy` publishes `public/` as a Cloudflare Worker with static assets (`wrangler.jsonc`). `main` only, and only when the token is set |

## One-off setup (needs the owner)

1. GitLab: create a project access token (Maintainer, `write_repository`) and add it to GitHub as the repository secret `GITLAB_TOKEN`. Until then the mirror workflow does nothing and says so.
2. Cloudflare: create an API token (My Profile > API Tokens > Create Token > Custom). Permissions: Account > Workers Scripts > Edit. Account resources: your account only. Cloudflare's docs say routes and custom domains also need Zone > Workers Routes > Edit, so add that for the bluelayersystems.com zone if you want wrangler to manage the domain later.
3. GitLab > Settings > CI/CD > Variables: `CLOUDFLARE_API_TOKEN` (masked, protected) and `CLOUDFLARE_ACCOUNT_ID`. No project needs creating first: the first `wrangler deploy` creates the Worker `bls-algo-lab` and gives it a `*.workers.dev` address.
4. Cloudflare > Workers & Pages > bls-algo-lab > Settings > Domains & Routes: add the custom domain `lab.bluelayersystems.com`. Once it loads, add `"workers_dev": false` to `wrangler.jsonc` so the site has one hostname only.

## Members area (`/lab/vip/`)

Today `/lab/vip/` is a placeholder with no content. The site lives at `https://lab.bluelayersystems.com/` (`/` redirects to `/lab/`); the main site only links to it. Login must be enforced at the edge, never in page JavaScript:
Cloudflare Zero Trust > Access > Applications > self-hosted, hostname `lab.bluelayersystems.com`, path `lab/vip` (workers.dev is off in wrangler.jsonc; no apex route is used),
policy *Allow* for your email or an Entra ID group. Put the real content under `web/static/lab/vip/` only after that policy exists and you have checked a logged-out browser gets the Access login page, not the page.

## Things to know

- `catalog/toys.json` assigns every algorithm a toy figure; the generator fails if one is missing.
- `cmd/wasmlab/samples.json` holds the playground starting inputs (single source for the page and the Go code).
- The story page is generated: edit `tools/gencat/story.html` or `toys.js`, then `make lab`.
