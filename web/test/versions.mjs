// Third-party versions named in the Help pages and the Markdown docs must match
// the build files that pin them. Run with `npm run test:versions`.
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

const root = join(import.meta.dirname, "..", "..");
const read = path => readFileSync(join(root, path), "utf8");
const listed = (dir, pattern) => readdirSync(join(root, dir)).filter(name => pattern.test(name)).map(name => `${dir}/${name}`);

const documents = [
  ...listed("web/src/help", /\.ts$/),
  ...listed(".", /^README.*\.md$/),
  ...listed("docs", /\.md$/),
  ...["android", "ios", "desktop"].flatMap(dir => listed(dir, /^README.*\.md$/)),
];

/** [what, build file, how the build file pins it, how the documents name it]. */
const pins = [
  ["centrifuge-java", "android/sdk/build.gradle.kts", /centrifuge-java:([\d.]+)"/, /centrifuge-java[ :](\d[\w.-]*)/g],
  ["Android SDK", "android/sdk/build.gradle.kts", /compileSdk = (\d+)/, /Android SDK (\d+)/g],
  ["JDK", ".github/workflows/ci.yml", /java-version: '(\d+)'/, /JDK (\d+)/g],
  ["Swift", "ios/Package.swift", /swift-tools-version: (\d+\.\d+)/, /Swift (\d+\.\d+)(?![.\d])/g],
  ["Go", "go.mod", /^go (\d+\.\d+)/m, /\bGo (\d+\.\d+)(?![.\d])/g],
  ["Node.js", "Dockerfile", /^FROM node:(\d+)/m, /Node\.js (\d+)/g],
  ["MySQL", ".github/workflows/ci.yml", /image: mysql:(\d+\.\d+)/, /MySQL (\d+\.\d+)(?![.\d])/g],
  ["nginx", "deploy/compose.yml", /image: nginx:(\S+)/, /nginx:(\d[\w.-]*)/g],
];

for (const [what, file, pin, mention] of pins) {
  test(`${what} matches ${file}`, () => {
    const pinned = read(file).match(pin)?.[1];
    assert.ok(pinned, `${file} no longer pins ${what}; update this test`);
    const wrong = [];
    let help = 0;
    for (const document of documents) {
      for (const [, named] of read(document).matchAll(mention)) {
        if (named !== pinned) wrong.push(`${document}: ${what} ${named}`);
        else if (document.startsWith("web/src/help/")) help++;
      }
    }
    assert.deepEqual(wrong, [], `${file} pins ${what} ${pinned}`);
    assert.ok(help > 0, `the Help pages no longer name ${what}; remove it from this test`);
  });
}
