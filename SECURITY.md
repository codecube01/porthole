# Security policy

porthole handles proxy credentials and controls where your traffic goes, so
security reports are welcome.

## Reporting a vulnerability

Please report privately through GitHub:
**Security → Report a vulnerability** on
<https://github.com/codecube01/porthole/security/advisories/new>.

Do not open a public issue for a vulnerability. Include the version
(`porthole version`, or `version` from `GET /api/meta`), what an attacker can
do, and steps to reproduce. You should get a first reply within a week.

## Supported versions

Only the latest release gets fixes.

## Scope

The threat model is a single user on their own machine. Everything binds to
`127.0.0.1`, and the API defends against other websites in your browser
(DNS rebinding, CSRF, framing). In scope:

- a web page or another origin reading state or changing it through the API;
- a web page reading the site rules through `/proxy.pac` (the PAC is meant for
  the system proxy and the browser's own proxy code, not for pages);
- secrets (keys, links, subscription URLs) leaking through the API, logs or the UI;
- the Chrome extension leaking state to, or being driven by, pages other than the porthole UI;
- a `.porthole` file doing more than selecting one of your own tunnels.

Out of scope: an attacker who already runs code as you on the machine, and
setups that publish porthole's ports beyond `127.0.0.1`.
