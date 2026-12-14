// The release the Help pages describe. One source of truth: the vMAJOR.MINOR.PATCH
// git tag that CI releases. Read by vite.config.js and vite.help-pages.config.js,
// which hand the result to the page as __HELP_RELEASE__ (web/src/help/release.ts).
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));
const tagPattern = /^v\d+\.\d+\.\d+$/;

function git(...args) {
  try {
    return execFileSync("git", args, { cwd: root, encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], windowsHide: true }).trim() || undefined;
  } catch {
    return undefined;
  }
}

/** owner/name of the GitHub repository: the Actions variable, else the origin remote. */
function repository() {
  const named = process.env.GITHUB_REPOSITORY ?? git("remote", "get-url", "origin")?.match(/github\.com[:/]([^/]+\/[^/]+?)(\.git)?$/)?.[1];
  return named && /^[\w.-]+\/[\w.-]+$/.test(named) ? named : undefined;
}

function described(repo, tag, assets) {
  const lower = repo.toLowerCase();
  return {
    tag,
    url: `https://github.com/${repo}/releases/tag/${tag}`,
    // The image name publish-containers in .github/workflows/ci.yml pushes.
    image: `ghcr.io/${lower}-server:${tag}`,
    ...assets,
  };
}

/** The latest published GitHub release with its assets, from the REST API. */
async function latestRelease(repo) {
  const headers = { accept: "application/vnd.github+json", "user-agent": "help-pages-build" };
  if (process.env.GITHUB_TOKEN) headers.authorization = "Bearer " + process.env.GITHUB_TOKEN;
  const response = await fetch(`https://api.github.com/repos/${repo}/releases/latest`, { headers, signal: AbortSignal.timeout(15_000) });
  if (!response.ok) throw new Error(`GitHub answered ${response.status} for the latest release of ${repo}`);
  const body = await response.json();
  if (!tagPattern.test(body.tag_name ?? "")) throw new Error(`The latest release of ${repo} has the tag "${body.tag_name}", not vMAJOR.MINOR.PATCH`);
  const assets = (body.assets ?? []).map(asset => ({ name: asset.name, size: asset.size, url: asset.browser_download_url }));
  return described(repo, body.tag_name, { published: body.published_at, assets });
}

/**
 * The files the Help snippets name. A published release must carry them; their
 * names follow the "Assemble release assets" step of .github/workflows/ci.yml.
 */
function namedAssets(tag) {
  return {
    compose: "mercury-compose.tar.gz",
    checksums: "SHA256SUMS",
    // npm pack of web/sdk, stamped with the tag's version.
    webSdk: `sevenlink-support-sdk-${tag.slice(1)}.tgz`,
    androidSdk: "mercury-android-sdk.aar",
    swiftSdk: "mercury-swift-sdk.zip",
  };
}

/**
 * Resolves the release:
 * - published (the GitHub Pages build): the latest GitHub release and its assets.
 *   On CI a failure stops the build; locally it falls back to git.
 * - IM_RELEASE_TAG (the server image build of a release tag), else an exact git tag.
 * Anything else is a development build: `version` is `git describe` or "dev", and
 * `release` is null so the snippets keep their placeholders.
 */
export async function releaseInfo({ published = false } = {}) {
  const repo = repository();
  const releases = repo ? `https://github.com/${repo}/releases` : null;
  if (published) {
    try {
      if (!repo) throw new Error("No GitHub repository: set GITHUB_REPOSITORY or a github.com origin remote");
      const release = await latestRelease(repo);
      const files = Object.entries(namedAssets(release.tag)).map(([key, name]) => [key, release.assets.find(asset => asset.name === name) ?? name]);
      const missing = files.filter(([, file]) => typeof file === "string").map(([, name]) => name);
      if (missing.length) throw new Error(`Release ${release.tag} lacks ${missing.join(", ")}, which the Help pages link to`);
      return { version: release.tag, releases, release: { ...release, files: Object.fromEntries(files) } };
    } catch (error) {
      if (process.env.CI) throw error;
      console.warn(`[release-info] ${error.message}; using git instead (no download list).`);
    }
  }
  const tag = process.env.IM_RELEASE_TAG || git("describe", "--tags", "--exact-match", "--match", "v*", "HEAD");
  if (tag && tagPattern.test(tag) && repo) return { version: tag, releases, release: described(repo, tag, {}) };
  return { version: git("describe", "--tags", "--match", "v*", "--dirty") ?? "dev", releases, release: null };
}
