// Read by Node before Backstage starts (node --require). Two things that Backstage's official image
// does not do by itself:
//
// 1. It adds Backstage's own two modules for Gitea, which lie beside this file as they are published:
//    the one finds the repositories for the catalog, the other is the action publish:gitea of templates.
// 2. Backstage names repositories by the address people open, and would go to them there. A pod may not
//    reach that address, or not trust its certificate. Requests to it go to GITEA_CLUSTER_URL instead.
const http = require('node:http');
const https = require('node:https');
const defaults = require('@backstage/backend-defaults');

if (process.env.GITEA_MODULES === 'true') {
  const create = defaults.createBackend;
  defaults.createBackend = (...args) => {
    const backend = create(...args);
    backend.add(require('./catalog/dist/index.cjs.js').default);
    backend.add(require('./scaffolder/dist/index.cjs.js').default);
    return backend;
  };
}

const from = process.env.GITEA_URL;
const to = process.env.GITEA_CLUSTER_URL;
if (to && to !== from) {
  // The same place at the other address, or nothing for all that is not Gitea's.
  const inside = href =>
    href === from || href.startsWith(`${from}/`) ? to + href.slice(from.length) : undefined;

  const fetch = globalThis.fetch;
  globalThis.fetch = (input, init) => {
    const request = input instanceof Request;
    const at = inside(request ? input.url : String(input));
    if (!at) return fetch(input, init);
    return fetch(request ? new Request(at, input) : at, init);
  };

  // The first push to a new repository goes this way (isomorphic-git).
  const outer = from.startsWith('https:') ? https : http;
  const send = { 'http:': http.request, 'https:': https.request };
  const request = outer.request;
  outer.request = (options, ...rest) => {
    if (options && options.hostname && options.path) {
      const { protocol = outer === https ? 'https:' : 'http:', hostname, port } = options;
      const at = inside(`${protocol}//${hostname}${port ? `:${port}` : ''}${options.path}`);
      if (at) {
        const url = new URL(at);
        const { agent, host, ...others } = options;
        return send[url.protocol](
          { ...others, protocol: url.protocol, hostname: url.hostname, port: url.port, path: url.pathname + url.search },
          ...rest,
        );
      }
    }
    return request(options, ...rest);
  };
}
