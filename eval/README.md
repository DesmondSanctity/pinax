# Search evaluation

`questions.json` holds 50 questions about five docs sites, each with the pages
that answer it. A question passes when one of those pages is in the top five
results of the `search_pages` tool.

The pages were picked at random and the questions written from their content,
before looking at any search results. Half are marked `tune` and may be used to
choose ranking settings. The other half are marked `holdout`: check them, but
don't tune against them, or the score stops meaning anything.

## Run it

This downloads about 1,400 pages. Use a separate home directory to leave your
own docs alone:

```sh
make build
export HOME=$(mktemp -d)
./bin/pinax add https://nextjs.org/docs --name nextjs
./bin/pinax add https://react.dev/learn --name react
./bin/pinax add https://resend.com/docs --name resend
./bin/pinax add https://modal.com/docs --name modal
./bin/pinax add https://docs.mono.co/docs --name mono
go run ./cmd/pinax-eval -v
```

38 of the questions also name the sections that answer them. The `section` score
counts how often the right page is in the top five and shows one of those. The
labels were chosen from the headings, before looking at which section search
picked.

`-v` lists the misses. `-across` searches all five sites at once.

## Results, December 2026

| Version                         | Top 5, all | Top 5, holdout | Top 1, all |
| ------------------------------- | ---------- | -------------- | ---------- |
| v0.5.1 (titles and URLs)        | 18/50      | 9/25           | 10/50      |
| v0.5.1 with the ranking fix     | 18/50      | 9/25           | 11/50      |
| v0.6 (page text)                | 45/50      | 20/25          | 35/50      |
| v0.6, all five sites at once    | 40/50      | 18/25          | 31/50      |
| v0.6.1                          | 45/50      | 20/25          | 34/50      |
| v0.6.1, all five sites at once  | 40/50      | 17/25          | 29/50      |
| v0.9, all five sites at once    | 45/50      | 21/25          | 33/50      |

From v0.9, a word's rarity is measured across every site being searched. Before
that, each site judged it alone. `go-questions.json` has 24 questions about six
Go modules, written before looking at any results. To run it, use `pinax init`
in a project with the modules and versions it names, then
`go run ./cmd/pinax-eval -questions eval/go-questions.json -across`. The right
page is in the top five for 23, up from 14 without that change.

The right section is shown for 22 of 38 questions in v0.6.1. Favouring sections
that contain more of the question's words was tried and rejected: it gained 2 on
the `tune` half and lost 3 on `holdout`.

The sites change over time, so expect small differences.
