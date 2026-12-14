/**
 * Structured help content. Every locale module exports the same shape, with the
 * same chapter and section ids, so anchors work in every language. Text is plain
 * strings or small segment arrays; nothing is parsed as Markdown or HTML.
 */

export type HelpLocale = "zh-CN" | "en-US" | "ms-MY";

/** An inline segment: plain text, a code span, a link or emphasised text. */
export type Segment = string | { code: string } | { href: string; text: string } | { strong: string };
/** Rich text: a plain string or a list of segments. */
export type Rich = string | Segment[];

/** A shared, untranslated code sample. */
export interface Sample { lang: string; code: string }

export type Block =
  | { type: "p"; text: Rich }
  | { type: "steps"; items: Rich[] }
  | { type: "list"; items: Rich[] }
  | { type: "note"; tone: "note" | "warning"; title?: string; text: Rich }
  | { type: "table"; head: string[]; rows: Rich[][] }
  | { type: "code"; sample: Sample; caption?: string }
  | { type: "flow"; label: string; steps: { title: string; detail?: string }[] }
  /** Mermaid source, rendered lazily; the source stays readable if rendering fails. */
  | { type: "diagram"; source: string; caption: string }
  /** The release of this build (release.ts): version, server image and downloads. */
  | { type: "release" };

export interface Section { id: string; title: string; blocks: Block[] }
/** One article: a page of its own in the help center menu. */
export interface Chapter { id: string; title: string; intro?: Block[]; sections: Section[] }
/** A menu group of articles. */
export interface Group { id: string; title: string; articles: Chapter[] }

export interface HelpUI {
  /** Document title and the h1. */
  title: string;
  tagline: string;
  brand: string;
  language: string;
  contents: string;
  openApp: string;
  console: string;
  apiReference: string;
  skip: string;
  copy: string;
  copied: string;
  copyFailed: string;
  /** Accessible name of a copy button; {lang} is replaced by the code language. */
  copyLabel: string;
  note: string;
  warning: string;
  backToTop: string;
  /** Heading of the article's own section list. */
  onThisPage: string;
  previous: string;
  next: string;
  /** Accessible name of the header version link; {version} is the tag. */
  releaseLabel: string;
  /** {version} and {date} (UTC) of the published release. */
  releasePublished: string;
  /** A release whose files are not listed in this build; {version} is the tag. */
  releaseFilesElsewhere: string;
  /** A development build; {version} is `git describe` or "dev". */
  releaseDevelopment: string;
  releaseNotes: string;
  releaseAll: string;
  releaseImage: string;
  releaseFile: string;
  releaseSize: string;
  releaseChecksums: string;
}

export interface HelpContent { locale: HelpLocale; ui: HelpUI; groups: Group[] }

/** Segment helpers keep the content modules short. */
export const c = (code: string): Segment => ({ code });
export const a = (text: string, href: string): Segment => ({ href, text });
export const b = (strong: string): Segment => ({ strong });
