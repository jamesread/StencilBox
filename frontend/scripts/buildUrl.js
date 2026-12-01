// builtPageUrl returns where a build config's built page is served: the server's external URL
// (STENCILBOX_BUILD_URL_BASE) when it is set, otherwise this server's own address.
export function builtPageUrl(externalUrl, outputDir) {
	if (externalUrl) {
		return externalUrl
	}
	const rel = String(outputDir ?? '').replace(/^\/+|\/+$/g, '')
	if (!rel) {
		return ''
	}
	return window.location.origin + '/' + rel
}
