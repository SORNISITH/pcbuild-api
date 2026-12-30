# pcbuild-api: Checks that PC parts fit together

**[Example](https://sornisith.github.io/example/pcbuild-api)**

Customers choose parts from your shop and see at once what does not fit: processor and mainboard, memory, case, cooler and power supply.

## Configuration

```go
builder := pcbuildapi.New(pcbuildapi.Config{Router: r, Parts: func(ctx context.Context, kind string) ([]pcbuildapi.Part, error) {
	return partsFromMyShop(ctx, kind) // kind "" = all parts
}})
err := builder.Init()
problems := builder.Check([]pcbuildapi.Part{cpu, board, ram})
```

### Config

| Field | Type | Default |
| --- | --- | --- |
| `Parts` | `func(ctx, kind string) ([]Part, error)` | required with `Router` |
| `Router` | `gin.IRouter` | none = no routes |
| `Prefix` | `string` | `"/api/pcbuild"` |
| `Rules` | `[]Rule` | `pcbuildapi.DefaultRules()` |
| `Single` | `[]string` | `cpu` `board` `case` `psu` `cooler` |
| `PowerReserve` | `int64` | `30` percent |
| `UI` | `Frontend` | none; `pcbuildui.New(pcbuildui.Config{})` |
| `Logger` | `*slog.Logger` | `slog.Default()` |

## Custom

```go
pcbuildapi.Config{Rules: append(pcbuildapi.DefaultRules(), pcbuildapi.Rule{
	A: "storage", B: "board", SpecA: "slot", SpecB: "slots", Fits: pcbuildapi.OneOf, Message: "the mainboard has no place for this drive",
})}
```

## API

- `pcbuildapi.New(config Config) *Module`, `(m *Module) Init() error`
- `Check(parts []Part) []Problem`: empty = they fit
- `Power(parts []Part) (watts int64, unknown []string)`
- `pcbuildapi.Same`, `OneOf`, `AtMost`: for your own rules

## Endpoints

| Method | Path | Returns |
| --- | --- | --- |
| `GET` | `/api/pcbuild/parts?kind=board&with=ID&with=ID` | parts with `fits` and `problems` |
| `POST` | `/api/pcbuild/check` `{"parts": ["ID"]}` | `{"ok": true, "problems": [], "missing": [], "price": 0, "watts": 0}` |

## Specs of the parts

| Kind | Specs |
| --- | --- |
| `cpu` | `socket` `watts` |
| `board` | `socket` `ram` `ram_slots` `form` |
| `ram` | `type` `modules` |
| `gpu` | `length` `watts` |
| `case` | `forms` `gpu_length` `cooler_height` |
| `cooler` | `sockets` `height` |
| `psu` | `watts` |

Lists with a comma: `"ATX, Micro-ATX"`. A missing spec gives a problem with `"sure": false`.

## Limits

- It knows only these rules: BIOS versions, cables and screws are not checked.
- `check` reads all parts each time: keep them in memory over some thousand parts.
