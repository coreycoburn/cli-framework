package commands

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/coreycoburn/cli-forge/pkg/forge"
	"github.com/spf13/cobra"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

// mermaidFenceRe matches goldmark's output for a ```mermaid fenced code block:
//
//	<pre><code class="language-mermaid">...escaped source...</code></pre>
//
// We rewrite it to <pre class="mermaid"> so mermaid.js renders it in-browser.
// The inner text stays HTML-escaped on purpose: mermaid reads the element's
// textContent, and entities like &lt;br/&gt; decode back to the literal <br/>
// the diagram source intended — putting raw <br/> here would let the browser
// parse it as a real element and corrupt the diagram.
var mermaidFenceRe = regexp.MustCompile(`(?s)<pre><code class="language-mermaid">(.*?)</code></pre>`)

// theme bundles the Tailwind Typography modifier, the mermaid theme, and the
// page background for a named look.
type pdfTheme struct {
	prose   string // Tailwind prose modifier class
	bg      string // body background class
	mermaid string // mermaid built-in theme name
}

var pdfThemes = map[string]pdfTheme{
	"light": {prose: "prose-slate", bg: "bg-white", mermaid: "default"},
	"dark":  {prose: "prose-invert", bg: "bg-slate-900", mermaid: "dark"},
}

// PdfCmd renders a Markdown document to a themed PDF. Markdown becomes HTML
// (goldmark + GFM), styled with Tailwind Typography, and any ```mermaid blocks
// are rendered to diagrams by mermaid.js — all in a single headless-Chrome pass
// that then prints to PDF. No manual diagram conversion required.
func PdfCmd() *cobra.Command {
	var (
		output string
		theme  string
		open   bool
	)

	cmd := &cobra.Command{
		Use:   "pdf [flags] <markdown-file>",
		Short: "Render Markdown to a themed PDF (Mermaid-aware)",
		Long: "Render a Markdown document to a themed PDF.\n\n" +
			"Markdown is styled with Tailwind Typography and any ```mermaid code\n" +
			"blocks are rendered as diagrams — all in one headless-Chrome pass\n" +
			"(requires: Google Chrome). Needs network access at render time to\n" +
			"load the Tailwind and Mermaid CDN scripts.\n\n" +
			"Flags:\n" +
			"  -o, --output   output PDF path (default: <input>.pdf)\n" +
			"      --theme    light (default) or dark\n" +
			"      --open     open the PDF when done",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := forge.OutputFrom(cmd)
			src := args[0]

			if _, err := os.Stat(src); os.IsNotExist(err) {
				return fmt.Errorf("file not found: %s", src)
			}
			th, ok := pdfThemes[theme]
			if !ok {
				return fmt.Errorf("invalid --theme %q (want: light, dark)", theme)
			}
			if output == "" {
				output = strings.TrimSuffix(src, filepath.Ext(src)) + ".pdf"
			}

			chrome, err := findChrome()
			if err != nil {
				return err
			}

			mdData, err := os.ReadFile(src)
			if err != nil {
				return err
			}

			htmlDoc, err := buildHTML(mdData, th)
			if err != nil {
				return err
			}

			// Render via a real on-disk file so the module <script> imports and
			// CDN fetches behave exactly as they would for file:// — data: URLs
			// trip CORS for ES module imports.
			tmp, err := os.CreateTemp("", "kit-pdf-*.html")
			if err != nil {
				return err
			}
			tmpPath := tmp.Name()
			defer os.Remove(tmpPath)
			if _, err := tmp.WriteString(htmlDoc); err != nil {
				tmp.Close()
				return err
			}
			tmp.Close()

			var pdfBuf []byte
			err = out.Spin(fmt.Sprintf("Rendering %s → PDF", filepath.Base(src)), func() error {
				var err error
				pdfBuf, err = renderPDF(chrome, "file://"+tmpPath)
				return err
			})
			if err != nil {
				return err
			}

			if err := os.WriteFile(output, pdfBuf, 0644); err != nil {
				return err
			}

			if open {
				_ = openFile(output)
			}

			if out.IsInteractive() {
				out.Success(fmt.Sprintf("Rendered %s → %s (%s)", src, output, humanBytes(len(pdfBuf))))
			} else {
				return out.JSON(map[string]any{
					"status":  "success",
					"from":    src,
					"to":      output,
					"bytes":   len(pdfBuf),
					"message": "pdf render complete",
				})
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "", "Output PDF path (default: <input>.pdf)")
	cmd.Flags().StringVar(&theme, "theme", "light", "Theme: light or dark")
	cmd.Flags().BoolVar(&open, "open", false, "Open the PDF when done")

	return cmd
}

// buildHTML converts Markdown to a self-contained HTML document: GFM rendering,
// mermaid fences rewritten for mermaid.js, wrapped in a Tailwind Typography
// shell that renders Tailwind and Mermaid client-side before printing.
func buildHTML(md []byte, th pdfTheme) (string, error) {
	gm := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(gmhtml.WithUnsafe()),
	)
	var body bytes.Buffer
	if err := gm.Convert(md, &body); err != nil {
		return "", err
	}

	content := mermaidFenceRe.ReplaceAllString(body.String(),
		`<div class="not-prose my-6 flex justify-center"><pre class="mermaid">$1</pre></div>`)

	return pdfTemplate(content, th), nil
}

func pdfTemplate(content string, th pdfTheme) string {
	return `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<script src="https://cdn.tailwindcss.com?plugins=typography"></script>
<style>
  @page { size: Letter; margin: 1in; }
  html, body { background: ` + bgHex(th) + `; }
  .mermaid svg { max-width: 100%; height: auto; }
</style>
</head>
<body class="` + th.bg + `">
<article class="prose ` + th.prose + ` max-w-none mx-auto px-8 py-6">
` + content + `
</article>
<script type="module">
  let done = () => { window.__kitDone = true; };
  try {
    const mermaid = (await import('https://cdn.jsdelivr.net/npm/mermaid@11/dist/mermaid.esm.min.mjs')).default;
    mermaid.initialize({ startOnLoad: false, theme: '` + th.mermaid + `' });
    await mermaid.run({ querySelector: '.mermaid' });
  } catch (e) {
    console.error('mermaid render failed:', e);
  } finally {
    done();
  }
</script>
</body>
</html>`
}

// bgHex returns a print background colour matching the theme, applied to
// html/body so PrintToPDF's background fill is correct even before Tailwind's
// utility classes are applied.
func bgHex(th pdfTheme) string {
	if th.mermaid == "dark" {
		return "#0f172a" // slate-900
	}
	return "#ffffff"
}

// renderPDF drives headless Chrome: load the page, wait for Tailwind + mermaid
// to finish (bounded), then print to PDF.
func renderPDF(chromePath, url string) ([]byte, error) {
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(chromePath),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancelAlloc()

	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()

	// Hard ceiling so a missing network (CDN never loads) can't hang forever.
	ctx, cancelTimeout := context.WithTimeout(ctx, 60*time.Second)
	defer cancelTimeout()

	var pdfBuf []byte
	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		waitRenderDone(20*time.Second),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuf = buf
			return nil
		}),
	)
	if err != nil {
		return nil, err
	}
	return pdfBuf, nil
}

// waitRenderDone polls for window.__kitDone, which the page sets once mermaid
// has run (or failed). On timeout it returns nil — best effort: we still print
// whatever rendered, so a no-network run yields a styled-but-diagramless PDF
// rather than an error.
func waitRenderDone(timeout time.Duration) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		deadline := time.Now().Add(timeout)
		for {
			var done bool
			_ = chromedp.Evaluate(`window.__kitDone === true`, &done).Do(ctx)
			if done {
				// Give Tailwind a beat to apply its injected styles.
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(250 * time.Millisecond):
				}
				return nil
			}
			if time.Now().After(deadline) {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(150 * time.Millisecond):
			}
		}
	})
}
