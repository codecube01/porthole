function FindProxyForURL(url, host) {
  host = host.toLowerCase();
  if (host.charAt(host.length - 1) === ".") host = host.slice(0, -1);
  // always direct: local names and private addresses
  if (isPlainHostName(host) || host === "localhost" || dnsDomainIs(host, ".local") ||
      /^(127|10)\.\d+\.\d+\.\d+$/.test(host) || /^192\.168\.\d+\.\d+$/.test(host) ||
      /^172\.(1[6-9]|2\d|3[01])\.\d+\.\d+$/.test(host) || /^169\.254\.\d+\.\d+$/.test(host) ||
      /^\[?(::1\]?$|f[cd][0-9a-f]*:|fe[89ab][0-9a-f]*:)/.test(host)) return "DIRECT";
  // site rules, most specific (longest) domain first
  if (host === "api.example.com" || dnsDomainIs(host, ".api.example.com")) return "PROXY 127.0.0.1:1082";
  if (host === "zz.example.org" || dnsDomainIs(host, ".zz.example.org")) return "PROXY 127.0.0.1:1081";
  if (host === "example.com" || dnsDomainIs(host, ".example.com")) return "PROXY 127.0.0.1:1081";
  return "DIRECT";
}
