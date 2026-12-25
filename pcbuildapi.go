// Package pcbuildapi:
//
//	builder := pcbuildapi.New(pcbuildapi.Config{Router: r, Parts: partsFromMyShop})
//	err := builder.Init()
//	problems := builder.Check([]pcbuildapi.Part{cpu, board, ram})
//
// Routes: GET /api/pcbuild/parts?kind=board&with=ID&with=ID  POST /api/pcbuild/check
// Custom: Config{Rules: append(pcbuildapi.DefaultRules(), myRule), PowerReserve: 40}
package pcbuildapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// Part [Public]: one part from the shop.
type Part struct {
	ID    string            `json:"id"`
	Kind  string            `json:"kind"` // "cpu" "board" "ram" "gpu" "case" "psu" "cooler" "storage"
	Name  string            `json:"name"`
	Price int64             `json:"price"` // cents
	Specs map[string]string `json:"specs"` // {"socket": "AM5"}
}

// Problem [Public]: why two parts do not fit.
type Problem struct {
	Parts   []string `json:"parts"` // IDs
	Message string   `json:"message"`
	Sure    bool     `json:"sure"` // false -> a value is missing, ask the shop
}

// Rule [Public]: compares parts of kind A with parts of kind B.
type Rule struct {
	A, B    string                 // "cpu", "board"
	SpecA   string                 // "socket"
	SpecB   string                 // "socket"
	Fits    func(a, b string) bool // pcbuildapi.Same, OneOf, AtMost
	Message string                 // "the processor does not fit on the mainboard"
}

// Frontend [Interface]: mounts the page.
type Frontend interface {
	Mount(router gin.IRouter, api string) error
}

// Config [Public]: settings and dependencies.
type Config struct {
	Router       gin.IRouter                                            // r, or nil -> no routes
	Parts        func(ctx context.Context, kind string) ([]Part, error) // required, all visible parts of a kind, "" = every kind
	Prefix       string                                                 // "/api/pcbuild" (default)
	Rules        []Rule                                                 // pcbuildapi.DefaultRules() (default)
	Single       []string                                               // []string{"cpu", "board", "case", "psu", "cooler"} (default), only one in a PC
	PowerReserve int64                                                  // 30 (default) percent more than all parts need
	UI           Frontend                                               // pcbuildui.New(pcbuildui.Config{}), or nil -> no page
	Logger       *slog.Logger                                           // slog.Default() (default)
}

// Module [Public]: checks if PC parts fit together.
type Module struct{ config Config }

// Same [Public]: both values are equal, "AM5" and "am5".
func Same(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) }

// OneOf [Public]: a is in the list b, "ATX" in "ATX, Micro-ATX".
func OneOf(a, b string) bool {
	return slices.ContainsFunc(strings.Split(b, ","), func(one string) bool { return Same(a, one) })
}

// AtMost [Public]: a is not bigger than b, "305 mm" and "320".
func AtMost(a, b string) bool {
	x, okA := number(a)
	y, okB := number(b)
	return okA && okB && x <= y
}

// number [Private]: reads the number at the start of a text, "305 mm" -> 305.
func number(text string) (float64, bool) {
	text = strings.TrimSpace(text)
	end := strings.IndexFunc(text, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
	if end >= 0 {
		text = text[:end]
	}
	n, err := strconv.ParseFloat(text, 64)
	return n, err == nil
}

// DefaultRules [Public]: the usual rules and the names of the specs.
func DefaultRules() []Rule {
	return []Rule{
		{"cpu", "board", "socket", "socket", Same, "the processor does not fit on the mainboard"},
		{"ram", "board", "type", "ram", Same, "the memory has the wrong type for the mainboard"},
		{"board", "case", "form", "forms", OneOf, "the mainboard is too big for the case"},
		{"cpu", "cooler", "socket", "sockets", OneOf, "the cooler does not fit on the processor"},
		{"gpu", "case", "length", "gpu_length", AtMost, "the graphics card is too long for the case"},
		{"cooler", "case", "height", "cooler_height", AtMost, "the cooler is too high for the case"},
	}
}

// New [Public]: creates the module.
func New(config Config) *Module {
	if config.Prefix == "" {
		config.Prefix = "/api/pcbuild"
	}
	if config.Rules == nil {
		config.Rules = DefaultRules()
	}
	if config.Single == nil {
		config.Single = []string{"cpu", "board", "case", "psu", "cooler"}
	}
	if config.PowerReserve == 0 {
		config.PowerReserve = 30
	}
	if config.Logger == nil {
		config.Logger = slog.Default()
	}
	return &Module{config}
}

// Init [Public]: checks the config and mounts the routes.
func (m *Module) Init() error {
	if m.config.Router == nil {
		return nil
	}
	if m.config.Parts == nil {
		return errors.New("pcbuild-api: Parts is required with Router")
	}
	m.config.Router.GET(m.config.Prefix+"/parts", m.handleParts)
	m.config.Router.POST(m.config.Prefix+"/check", m.handleCheck)
	if m.config.UI != nil {
		return m.config.UI.Mount(m.config.Router, m.config.Prefix)
	}
	return nil
}

// Check [Public]: returns every problem of the parts, empty = they fit.
func (m *Module) Check(parts []Part) []Problem {
	problems, kinds := []Problem{}, map[string][]Part{}
	for _, part := range parts {
		kinds[part.Kind] = append(kinds[part.Kind], part)
	}
	for _, kind := range m.config.Single {
		if len(kinds[kind]) > 1 {
			problems = append(problems, Problem{ids(kinds[kind]), "only one " + kind + " in a PC", true})
		}
	}
	for _, rule := range m.config.Rules {
		for _, a := range kinds[rule.A] {
			for _, b := range kinds[rule.B] {
				specA, specB := a.Specs[rule.SpecA], b.Specs[rule.SpecB]
				switch {
				case specA == "" || specB == "":
					problems = append(problems, Problem{[]string{a.ID, b.ID}, fmt.Sprintf("cannot check %s and %s, ask us", a.Name, b.Name), false})
				case !rule.Fits(specA, specB):
					problems = append(problems, Problem{[]string{a.ID, b.ID}, rule.Message, true})
				}
			}
		}
	}
	problems = append(problems, m.checkSlots(kinds)...)
	return append(problems, m.checkPower(parts, kinds["psu"])...)
}

// checkSlots [Private]: compares the memory modules with the slots of the mainboard.
func (m *Module) checkSlots(kinds map[string][]Part) []Problem {
	if len(kinds["board"]) != 1 || len(kinds["ram"]) == 0 {
		return nil
	}
	slots, known := number(kinds["board"][0].Specs["ram_slots"])
	need := 0.0
	for _, ram := range kinds["ram"] {
		modules, ok := number(ram.Specs["modules"]) // "2" for a pack of two
		if !ok {
			modules = 1
		}
		need += modules
	}
	if known && need > slots {
		return []Problem{{append(ids(kinds["ram"]), kinds["board"][0].ID), fmt.Sprintf("the mainboard has only %g memory slots", slots), true}}
	}
	return nil
}

// Power [Public]: returns the watts of all parts with the reserve; unknown lists parts without the spec "watts".
func (m *Module) Power(parts []Part) (watts int64, unknown []string) {
	sum := 0.0
	for _, part := range parts {
		if part.Kind == "psu" {
			continue
		}
		n, ok := number(part.Specs["watts"])
		if !ok && (part.Kind == "cpu" || part.Kind == "gpu") {
			unknown = append(unknown, part.ID)
		}
		sum += n
	}
	return int64(math.Ceil(sum * float64(100+m.config.PowerReserve) / 100)), unknown
}

// checkPower [Private]: compares the power supply with the need of all parts.
func (m *Module) checkPower(parts, psu []Part) []Problem {
	if len(psu) != 1 {
		return nil
	}
	need, unknown := m.Power(parts)
	has, known := number(psu[0].Specs["watts"])
	if known && float64(need) > has {
		return []Problem{{[]string{psu[0].ID}, fmt.Sprintf("the power supply is too weak, take %d W or more", need), true}}
	}
	if !known || len(unknown) > 0 {
		return []Problem{{append(unknown, psu[0].ID), "cannot check the power, ask us", false}}
	}
	return nil
}

// ids [Private]: returns the IDs of the parts.
func ids(parts []Part) []string {
	all := []string{}
	for _, part := range parts {
		all = append(all, part.ID)
	}
	return all
}

// pick [Private]: finds the parts by ID; the same ID twice is two parts.
func (m *Module) pick(ctx context.Context, wanted []string) (picked []Part, missing []string, err error) {
	missing = []string{}
	if len(wanted) == 0 {
		return nil, missing, nil
	}
	all, err := m.config.Parts(ctx, "")
	if err != nil {
		return nil, missing, err
	}
	byID := map[string]Part{}
	for _, part := range all {
		byID[part.ID] = part
	}
	for _, id := range wanted {
		if part, ok := byID[id]; ok {
			picked = append(picked, part)
		} else {
			missing = append(missing, id)
		}
	}
	return picked, missing, nil
}

// fail [Private]: writes an error to the log and answers 500.
func (m *Module) fail(c *gin.Context, err error) {
	m.config.Logger.Error("pcbuild-api: "+c.FullPath(), "error", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "something went wrong, try again"})
}

// handleParts [Route]: GET /api/pcbuild/parts?kind=board&with=ID&with=ID
func (m *Module) handleParts(c *gin.Context) {
	with := c.QueryArray("with")
	if c.Query("kind") == "" || len(with) > 30 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "kind is required, and 30 parts at most"})
		return
	}
	chosen, _, err := m.pick(c.Request.Context(), with)
	if err != nil {
		m.fail(c, err)
		return
	}
	parts, err := m.config.Parts(c.Request.Context(), c.Query("kind"))
	if err != nil {
		m.fail(c, err)
		return
	}
	before := m.Check(chosen)
	type item struct {
		Part
		Fits     bool      `json:"fits"`
		Problems []Problem `json:"problems"`
	}
	items := []item{}
	for _, part := range parts {
		// Only the problems that this part adds.
		problems := []Problem{}
		for _, problem := range m.Check(append(slices.Clone(chosen), part)) {
			if !slices.ContainsFunc(before, func(old Problem) bool { return reflect.DeepEqual(old, problem) }) {
				problems = append(problems, problem)
			}
		}
		items = append(items, item{part, !slices.ContainsFunc(problems, func(p Problem) bool { return p.Sure }), problems})
	}
	c.JSON(http.StatusOK, items)
}

// handleCheck [Route]: POST /api/pcbuild/check
func (m *Module) handleCheck(c *gin.Context) {
	var in struct {
		Parts []string `json:"parts"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(&in); err != nil || len(in.Parts) > 30 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "send 30 parts at most"})
		return
	}
	parts, missing, err := m.pick(c.Request.Context(), in.Parts)
	if err != nil {
		m.fail(c, err)
		return
	}
	var price int64
	for _, part := range parts {
		price += part.Price
	}
	problems := m.Check(parts)
	watts, _ := m.Power(parts)
	c.JSON(http.StatusOK, gin.H{
		"ok": len(missing) == 0 && !slices.ContainsFunc(problems, func(p Problem) bool { return p.Sure }), "problems": problems, "missing": missing, "price": price, "watts": watts,
	})
}
