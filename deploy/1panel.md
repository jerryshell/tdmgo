# Exposing tdmgo behind 1Panel

This is one way to put the miner on the internet: 1Panel runs OpenResty, and
OpenResty forwards to the miner on `127.0.0.1:8000`. Names are written as
`tdm.example.com` and `<user>`. Use your own.

The app itself does not care which proxy answers it. Three things must be true
whatever the proxy is:

- The public name is in `APP_URL`, because `TrustHosts` trusts only that host
  and `localhost`. Otherwise every page is a 400.
- The proxy sets `X-Forwarded-Proto`, so the app knows it is behind TLS.
- The log stream must stay open, which needs the two proxy settings below.

## Create the site

1. 1Panel, **Websites**, then **Create website**.
2. Choose **Proxy**, not **Static**.
3. Set the domain you own, for example `tdm.example.com`.
4. Set the proxy address to `http://127.0.0.1:8000`.
5. Save.

1Panel writes the site to `/opt/1panel/www/sites/<domain>/`. The proxy form
manages `proxy/root.conf` and nothing else in that folder.

## Certificate

Either one works:

- **1Panel**: the site's SSL tab, **Let's Encrypt**, then apply. Requires the
  domain to point at the server first.
- **Cloudflare in front**: set the TLS mode to Full (strict). Then install an
  origin certificate. 1Panel's SSL tab accepts a pasted certificate and key.

Reach the miner only through the proxy. It listens on every interface by
default, so set `SERVER_HOST=127.0.0.1` and let the proxy answer on ports 80
and 443.

## Keep the log stream open

The Logs page holds one connection and reads events from it. A buffering proxy
or a one-minute idle timeout makes that page update only every few seconds.
OpenResty does both by default, so add a file beside the proxy config:

`/opt/1panel/www/sites/<domain>/proxy/stream.conf`

```nginx
location = /api/logs/stream {
    proxy_pass http://127.0.0.1:8000;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header Connection "";
    proxy_buffering off;
    proxy_cache off;
    proxy_read_timeout 1d;
    proxy_send_timeout 1d;
    gzip off;
}
```

A separate file is deliberate. 1Panel rewrites `root.conf` when the proxy form
is saved, and leaves every other file in `proxy/` alone, so this one survives an
edit in the interface. The site config includes `proxy/*.conf`, so the file is
picked up without another step.

Test and reload inside the OpenResty container, which is how 1Panel keeps it:

```bash
container=$(sudo docker ps --format '{{.Names}}' | grep openresty)
sudo docker exec "$container" /usr/local/openresty/bin/openresty -t
sudo docker exec "$container" /usr/local/openresty/bin/openresty -s reload
```

## Security headers

Two places, pick one:

- **Cloudflare**, a Transform Rule that sets `Strict-Transport-Security`,
  `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`
  and `X-Frame-Options: DENY` on every response. This survives 1Panel edits.
- **OpenResty**, in the site file `/opt/1panel/www/conf.d/<domain>.conf`, inside
  the `server` block. Note that 1Panel regenerates this file when the site is
  edited, so the lines have to be put back.

## Real client addresses

Cloudflare names the client in `CF-Connecting-IP`, and leaves the proxy address
in `X-Real-IP`. The miner reads them in that order, so a refusal names the
client, not the edge:

```
access denied ip=203.0.113.7 reason=invalid path=/api/status
```

The miner believes those headers only from a peer in `TRUSTED_PROXIES`, which
defaults to loopback and the private ranges. Behind 1Panel the peer is
`127.0.0.1`, so the default covers it.

That order is safe only while the proxy is the only way in. Firewall the origin
to Cloudflare's ranges, or keep the app on loopback and reach it through the
proxy, so nobody can set those headers themselves.

## Check it

```bash
curl -s -o /dev/null -w '%{http_code}\n' https://tdm.example.com/up          # 200
curl -s -o /dev/null -w '%{http_code}\n' https://tdm.example.com/access      # 200
curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' https://tdm.example.com/   # 302 to /access
```

A 400 on every page means `APP_URL` does not match the name you used.

The log stream answers at once and keeps answering:

```bash
curl -sN -H 'Authorization: Bearer <token>' \
  'https://tdm.example.com/api/logs/stream?account=1' | head -5
```

## fail2ban

`tdmgo.filter` and `tdmgo.local` live in this folder. Set `logpath` in the jail
to the file pm2 writes, then check the pattern against a real log before
enabling it:

```bash
sudo fail2ban-regex /home/<user>/.pm2/logs/tdmgo-error.log \
  /etc/fail2ban/filter.d/tdmgo.conf
```

## Before the first visitor

Create an access token under Settings, Access. The first one is an admin token
and signs in the browser that made it. An instance without a token is open to
anyone who finds the address.
