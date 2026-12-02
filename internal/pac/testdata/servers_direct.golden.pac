function FindProxyForURL(url, host) {
  host = host.toLowerCase();
  if (host.charAt(host.length - 1) === ".") host = host.slice(0, -1);
  // always direct: local names and private addresses
  if (isPlainHostName(host) || host === "localhost" || dnsDomainIs(host, ".local") ||
      /^(127|10)\.\d+\.\d+\.\d+$/.test(host) || /^192\.168\.\d+\.\d+$/.test(host) ||
      /^172\.(1[6-9]|2\d|3[01])\.\d+\.\d+$/.test(host) || /^169\.254\.\d+\.\d+$/.test(host) ||
      /^\[?(::1\]?$|f[cd][0-9a-f]*:|fe[89ab][0-9a-f]*:)/.test(host)) return "DIRECT";
  // porthole's own nodes and subscriptions: Docker Desktop sends container
  // traffic through this file too, so these must not loop into a tunnel
  if (host === "2001:db8::5" ||
      host === "203.0.113.7" ||
      host === "[2001:db8::5]" ||
      host === "bound.example.net" ||
      host === "cached.example.net" ||
      host === "node.example.net" ||
      host === "sub.example.org") return "DIRECT";
  // site rules, most specific (longest) domain first
  if (host === "example.net" || dnsDomainIs(host, ".example.net")) return "PROXY 127.0.0.1:1081";
  return "PROXY 127.0.0.1:1082";
}
