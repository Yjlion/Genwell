# Building

You need Go and Node.js.

```bash
cd web && npm ci && npm run build && cd ..
go build -o genwell .
```

On Windows, run this before `go build` to give the program its icon and version details:

```bash
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64
```

## Try it without a graphics card

`go run ./cmd/fakekobold` starts a stand-in koboldcpp, which answers with test patterns.

## Tests

```bash
go test ./...
```

The end-to-end tests drive the real program in a browser:

```bash
go build -o dist/genwell-test . && go build -o dist/fakekobold ./cmd/fakekobold
cd web && npx playwright install chromium && npx playwright test
```

On Windows, add `.exe` to both file names. [build.yml](https://github.com/yjlion/genwell/blob/main/.github/workflows/build.yml) runs the same tests on Windows and Linux.

## Retake the screenshots

After the two `go build` commands above, the same tests also take the screenshots in these pages:

```bash
cd web && SHOTS=../docs/screenshots npx playwright test
```

## This website

GitHub Pages builds it from the `docs` folder on `main`. The pages are ordinary Markdown files.

## Release notes

Each version has its own file in `docs/releases`, named after the tag, such as `v0.9.0.md`. A tag without one is not released.
