/**
 * The release this build of the Help pages describes, resolved at build time by
 * web/release-info.mjs from the git tag or the published GitHub release.
 */

export interface ReleaseAsset { name: string; size: number; url: string }

export interface Release {
  /** vMAJOR.MINOR.PATCH */
  tag: string;
  /** The GitHub release page. */
  url: string;
  /** The server image of this release. */
  image: string;
  /** ISO time, known only from the published release. */
  published?: string;
  /** The release files, known only from the published release. */
  assets?: ReleaseAsset[];
  /** The files the snippets name, present with `assets`. */
  files?: Record<"compose" | "checksums" | "webSdk" | "androidSdk" | "swiftSdk", ReleaseAsset>;
}

export interface ReleaseInfo {
  /** The release tag, or for a development build `git describe` or "dev". */
  version: string;
  /** The list of all releases, when the repository is known. */
  releases: string | null;
  /** Set only when the build is a release. */
  release: Release | null;
}

declare const __HELP_RELEASE__: ReleaseInfo | undefined;

// Vite defines __HELP_RELEASE__ for the page. vite.help-pages.config.js also loads
// the content modules in Node for their article ids alone; there it is undefined.
export const info: ReleaseInfo = typeof __HELP_RELEASE__ === "undefined"
  ? { version: "dev", releases: null, release: null }
  : __HELP_RELEASE__;

export const release = info.release;

