# Nodex

Nodex presents a Dell OS9 switch to UniFi Network using read-only SNMP and the unofficial UniFi inform protocol.

Tested with a Dell EMC S5048F-ON running OS9 9.14. Other OS9 switches with compatible SNMP tables and recognizable, consecutively numbered physical interfaces may work, but are untested. UniFi configuration changes do **not** configure the Dell switch.

Nodex reports port state and counters, LLDP neighbors, learned MACs, LAG membership, and available optics diagnostics. UniFi's LAG member, MAC, and topology displays remain experimental and may require controller-side configuration.

## Quick start

Install Docker and Docker Compose on the host before starting Nodex. The image build targets Linux `amd64` and `arm64`.

1. Download the setup wizard and Compose file into a new `nodex` directory, then run the wizard:

   ```sh
   (mkdir nodex && cd nodex && mkdir scripts && curl -fsSL https://raw.githubusercontent.com/NinePiece2/Nodex/main/scripts/setup.sh -o scripts/setup.sh && curl -fsSL https://raw.githubusercontent.com/NinePiece2/Nodex/main/docker-compose.yml -o docker-compose.yml && sh ./scripts/setup.sh)
   ```

   Review the [setup script](https://github.com/NinePiece2/Nodex/blob/main/scripts/setup.sh) before running downloaded code. The command refuses to overwrite an existing `nodex` directory; if a download fails, remove the incomplete directory before retrying. It guides you through switch SNMP, device identity, UniFi model and version, and uplink settings; it does not configure the switch.
2. Start Nodex from the new directory:

   ```sh
   cd nodex
   docker compose up -d
   docker compose logs -f
   ```

If you already cloned the repository, run `sh ./scripts/setup.sh` there instead, or copy `.env.example` to `.env` and edit it manually.

Without `SNMP_COMMUNITY`, the adapter reports a synthetic 54-port S5048F-ON layout. SNMPv2c communities are unencrypted; restrict access to the adapter's source IP on a trusted network. See [switch SNMP setup](docs/content/configuration.mdx#on-the-switch).

Use the [UniFi device catalogue](https://tnware.github.io/unifi-controller-api/reference/devices) to look up model and display names. 

Published releases produce `ghcr.io/ninepiece2/nodex:<release-tag>`; stable releases also update `:latest`. Pre-releases do not update `:latest`, and main-branch builds use `:dev`. Choose a UniFi model with a suitable port layout; display compatibility is not guaranteed. Existing installations should run `docker compose down --remove-orphans` before starting Nodex; this preserves the state volume unless `--volumes` is specified.

Maintainers can copy the [release template](.github/RELEASE_TEMPLATE.md) into a GitHub release. Release tags must also be valid Docker tags and cannot be `latest` or `dev`.

## Run locally

With Go 1.25 or newer and `.env` configured:

```bash
./scripts/run-local.sh
```

The script sends real informs to the controller and stores private state in `.local/state.json`. Protect the state and do not share it between devices.

## Documentation

- [Configuration](docs/content/configuration.mdx): all variables, model and version selection, debug logs, and switch SNMP setup.
- [Adoption and telemetry](docs/content/adoption-and-telemetry.mdx): networking, SNMP, LAGs, optics, and limitations.
- [Support Nodex](https://nodex.romitsagu.com/support): optional tips and sponsorship.

## Development

```sh
sh ./scripts/check.sh
docker build -t nodex .
```

### Documentation site

The Next.js and Fumadocs site in [`docs/`](docs/) serves documentation at `/`.
Use Node.js 22.19+ (22.x) or 23.5+.

#### Run locally

```sh
cd docs
npm ci
npm run dev
```

Open [localhost:3000](http://localhost:3000).

#### Content

- Add MDX pages with a `title` in [`docs/content/`](docs/content/); use an `icon` frontmatter field for a Lucide icon and [`meta.json`](docs/content/meta.json) to set sidebar order.
- MDX pages offer Markdown copy/view and GitHub source/edit links. Markdown indexes are available at `/llms.txt` and `/llms-full.txt`.
- The React-based support page is at [`docs/app/(docs)/support/page.tsx`](docs/app/%28docs%29/support/page.tsx); it is included in the sitemap but not the Markdown indexes.
- The sitemap is available at [`/sitemap.xml`](https://nodex.romitsagu.com/sitemap.xml).
- Each page includes Open Graph and Twitter metadata with a shared Nodex preview image.
- The logo and favicon are defined in [`nodex-logo.ts`](docs/lib/nodex-logo.ts); the favicon is served at `/icon.svg`.

#### Cloudflare Workers

From `docs/`, use `npm run preview` to test the Worker or `npm run deploy` to build and deploy it. The Worker is now named `nodex-docs`; migrate any existing custom routes and secrets to the new Worker. For Cloudflare Workers Builds:

| Setting | Value |
| --- | --- |
| Root directory | `docs` |
| Build command | `npm run build:worker` |
| Deploy command | `npx wrangler deploy` |

#### GitHub stars

For private repositories, the sidebar star count needs a fine-grained `GITHUB_TOKEN` with read-only repository metadata access. Set it in `docs/.env.local` for Next.js, `docs/.dev.vars` for Workers preview, or as a Worker secret with `npx wrangler secret put GITHUB_TOKEN` from `docs/`. The token stays server-side; public repositories need no token.

The star count is cached in server memory for 15 minutes by default. Set `GITHUB_STARS_CACHE_TTL_SECONDS` to a positive integer to change the lifetime, using `docs/.env.local`, `docs/.dev.vars`, or a Cloudflare Worker environment variable. Invalid values are logged and use the default. Each server process or Worker isolate has its own temporary cache, which can be cleared on restart.

## Acknowledgments

- [unifi-cisco-switch](https://github.com/keganpowers34/unifi-cisco-switch) by keganpowers34 was an inspiration and reference for this project.
- Armstrong, Colin (seeARMS). [Keystone](https://keystone.armstr.ng). [Source code](https://github.com/seeARMS/keystone) and [citation metadata](https://github.com/seeARMS/keystone/blob/main/CITATION.cff).

## Disclaimer
This project is unofficial and is not affiliated with, endorsed by, or sponsored by Ubiquiti Inc. or Dell. No vendor firmware or proprietary binaries are included.