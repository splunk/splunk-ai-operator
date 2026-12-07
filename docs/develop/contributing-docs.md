---
title: Write and publish docs
parent: Contribute
nav_order: 1
description: "How the AI tier docs site is built, where each kind of content goes, and the rules every page follows."
---

# Write and publish docs

The AI tier docs live in the `docs/` folder of [splunk/splunk-ai-operator](https://github.com/splunk/splunk-ai-operator). Engineers change docs in the same pull request as the code. GitHub Actions builds the site with [Jekyll](https://jekyllrb.com/) and the [Just the Docs](https://just-the-docs.com/) theme and publishes it to GitHub Pages. It's the same setup as the [Splunk Operator for Kubernetes docs](https://splunk.github.io/splunk-operator/).

## Where content goes

| Content | Where |
|---|---|
| Install, configure, connect, operate, troubleshoot, reference | This site (`docs/`) |
| Product overview, Cloud Connected comparison, app behavior with AI tier | help.splunk.com. It links here for tasks. |
| Listing, version, and links | Splunkbase app 9666. It links here. |
| Contributor setup and design notes | `docs/develop/` or the repository's `CONTRIBUTING.md` |

Never copy a procedure from this site to another surface. Link to it instead.

## Site structure

| Section | Folder | Page type |
|---|---|---|
| Get started | `get-started/` | Explanations and the 7-step overview |
| Install | `install/` | One how-to per deployment path |
| Connect Splunk | `connect/` | How-tos |
| Operate | `operate/` | How-tos |
| Troubleshoot | `troubleshoot/` | Symptom tables and known issues |
| Reference | `reference/` | Facts, mostly generated |
| Contribute | `develop/` | Contributor docs |

Each page does one job. A procedure appears on exactly one page, and other pages link to it. Platform differences go in sections or tables inside one page, not in parallel guides.

## Front matter and navigation

Every page starts with front matter. Just the Docs builds the left navigation from it:

```yaml
---
title: Bare metal or VMs (connected)   # shown in the nav and the browser tab; keep it short
parent: Install                        # exact title of the section's index page
nav_order: 1                           # position within the parent
description: "One sentence. Shown on the section page and in search results."
---
```

Section index pages set `has_children: true`. The page's `# heading` can be longer than its nav title. See [Just the Docs navigation](https://just-the-docs.com/docs/navigation/).

## Add a page

1. Create the `.md` file in the right section folder, with front matter as above.
2. Pick a `nav_order`. If you insert between pages, renumber the pages after it.
3. Add the page to its section's `index.md` page, which lists the section's pages by hand.
4. Add a **Next step** link at the end of the page, and update the **Next step** link on the page before it.
5. Link new terms to the [Glossary](../reference/glossary.md), or add them there.
6. Run `docs.py check`.

## Links

- **Between pages on this site:** relative links to the `.md` file, for example `[Check the platform](../install/verify.md#run-the-checks)`. They work on github.com and on the site.
- **To source files in the repository:** full GitHub URLs. Link `main` for the detailed guides in `docs/ai-tier-docs/` and `docs/ai-pod-docs/`, or a release tag for files tied to a release.
- **Never** link files on the `ai-tier-ga` branch or a `release/*` branch, and never leave readers to guess which ref to clone. The only place a ref appears is the generated clone command, which comes from `_data/ai_tier.yml`. `docs.py check` blocks the old patterns.
- **To help.splunk.com:** use the `?resourceId=` links, which survive page moves.

## Release facts come from one file

Versions, hardware, ports, install times, installer tool versions, and the image list live in `docs/_data/ai_tier.yml`. Pages show them in generated blocks:

```markdown
 <!-- BEGIN GENERATED: compat-splunk -->
 (table written by docs.py; don't edit by hand)
 <!-- END GENERATED: compat-splunk -->
```

(Real markers start at the beginning of the line.)

To change a version, edit `_data/ai_tier.yml` and run:

```bash
python3 docs/_tools/docs.py generate
```

Prose still mentions the release number in places, for example "in 1.0.0". When a release ships, also search for the old number and update the prose:

```bash
grep -rn '1\.0\.0' docs --include=*.md | grep -v '_data'
```

## Check before you push

```bash
pip install pyyaml markdown
python3 docs/_tools/docs.py check            # links, anchors, navigation, generated blocks, banned patterns
python3 docs/_tools/docs.py check --strict   # also fails on TODO and "verify" notes; run before a release
```

To see the real site locally:

```bash
cd docs
bundle install
bundle exec jekyll serve   # http://127.0.0.1:4000/splunk-ai-operator/
```

CI runs `docs.py check`, builds the site, and checks every internal link in the built HTML on each pull request. A weekly job checks external links, including help.splunk.com and Splunkbase.

## Callouts

Use these on the line before a paragraph or block quote:

| Callout | Use for |
|---|---|
| `{: .note }` | Helpful context, and handoffs to another guide |
| `{: .tip }` | Optional shortcuts |
| `{: .important }` | Something the reader must do or know to succeed |
| `{: .warning }` | Risk of data loss, downtime, or an unsupported setup |
| `{: .todo }` | Draft only: a fact to confirm, written as `TODO(owner): ...`. `check --strict` fails while any remain. |

In `_data/ai_tier.yml`, a `verify:` key on an entry marks a value that sources disagree on. It renders as a `todo` callout under the table.

When a step is documented only in one of the detailed guides, use a `note` with this wording: `**This step is in another guide.** In <linked guide>, do only the section <X>. Stop at the end of that section, then come back here and continue with <Y>.`

## Style

- Follow Splunk docs style. Write "AI tier", not "AI Tier" or "AI-Tier". Use the product names in the [Glossary](../reference/glossary.md).
- Sentence-case headings. Number procedure steps.
- Write for a Splunk or platform admin who hasn't used AI tier before. Explain a term the first time you use it or link to the glossary.
- Put the most common path first. Put expert material, such as `kubectl` debugging, in troubleshooting or reference.
- Don't describe unreleased features or dates. Merge docs for a feature when the feature ships.

## Review and publishing

- Docs pull requests need review from a docs owner and an engineer who knows the feature. `CODEOWNERS` assigns them for `docs/`.
- The site is published from `main` when changes merge.
- After each release, update help.splunk.com and Splunkbase if their links or versions change.
