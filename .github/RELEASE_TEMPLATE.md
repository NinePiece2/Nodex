## What's changed

- 

## Upgrade notes

- 

## Updating

After the release image build completes, run from your Nodex Compose directory:

```sh
docker compose pull nodex
docker compose up -d nodex
docker compose logs -f nodex
```

The default `:latest` image tracks stable releases. For a pre-release or a specific version, change the image tag in your Compose file to the release tag before pulling. Keep the existing state volume; if you remove it you'll have to re-adopt the device.
