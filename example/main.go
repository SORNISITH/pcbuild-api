// Demo of pcbuild-api: go run ./example, then open http://127.0.0.1:8148
package main

import (
	"context"
	_ "embed"
	"html/template"
	"log"
	"net/http"

	pcbuildapi "github.com/SORNISITH/pcbuild-api"
	themeui "github.com/SORNISITH/theme-ui"
	"github.com/gin-gonic/gin"
)

//go:embed index.html
var pageText string

var page = template.Must(template.New("page").Parse(pageText))

// check [Private]: stops the demo on a setup error.
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	parts := []pcbuildapi.Part{
		{ID: "cpu1", Kind: "cpu", Name: "Ryzen 5 7600", Price: 22900, Specs: map[string]string{"socket": "AM5", "watts": "65"}},
		{ID: "cpu2", Kind: "cpu", Name: "Core i5-14400", Price: 21900, Specs: map[string]string{"socket": "LGA1700", "watts": "65"}},
		{ID: "mb1", Kind: "board", Name: "B650M Pro", Price: 14900, Specs: map[string]string{"socket": "AM5", "ram": "DDR5", "form": "Micro-ATX"}},
		{ID: "ram1", Kind: "ram", Name: "16GB DDR5-6000", Price: 6500, Specs: map[string]string{"type": "DDR5", "watts": "5"}},
		{ID: "ram2", Kind: "ram", Name: "16GB DDR4-3200", Price: 3900, Specs: map[string]string{"type": "DDR4", "watts": "5"}},
		{ID: "gpu1", Kind: "gpu", Name: "RTX 4060", Price: 29900, Specs: map[string]string{"length": "242 mm", "watts": "115"}},
		{ID: "case1", Kind: "case", Name: "Compact M-ATX", Price: 5900, Specs: map[string]string{"forms": "Micro-ATX, Mini-ITX", "gpu_length": "320 mm", "cooler_height": "160 mm"}},
		{ID: "psu1", Kind: "psu", Name: "550W Bronze", Price: 5500, Specs: map[string]string{"watts": "550"}},
	}

	r := gin.New()
	check(themeui.New(themeui.Config{Router: r, Pick: func(c *gin.Context) themeui.Theme {
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		return theme
	}}).Init())
	r.GET("/", func(c *gin.Context) {
		if name, set := c.GetQuery("theme"); set {
			if theme, ok := themeui.Find(name); ok {
				c.SetCookie("theme", theme.Name, 0, "/", "", false, true)
			} else {
				c.SetCookie("theme", "", -1, "/", "", false, true)
			}
			c.Redirect(http.StatusSeeOther, "/")
			return
		}
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		c.Header("Content-Type", "text/html; charset=utf-8")
		if err := page.Execute(c.Writer, gin.H{"Themes": themeui.Themes, "Theme": theme}); err != nil {
			log.Print(err)
		}
	})

	builder := pcbuildapi.New(pcbuildapi.Config{
		Router: r,
		Parts: func(_ context.Context, kind string) ([]pcbuildapi.Part, error) {
			if kind == "" {
				return parts, nil
			}
			var out []pcbuildapi.Part
			for _, p := range parts {
				if p.Kind == kind {
					out = append(out, p)
				}
			}
			return out, nil
		},
	})
	check(builder.Init())
	check(r.Run("127.0.0.1:8148"))
}
