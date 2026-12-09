# Custom widgets

A custom widget implements `Build(ctx BuildContext) Widget`.

![A custom Greeting widget displaying Hello, Terma!](../assets/widgets/custom-widgets.svg)

## [Example](index.md#run-an-example)

```go
--8<-- "docs/widget-examples/display/examples.go:custom-widgets"
```

## Behavior

- A composite widget returns other widgets from `Build()`.
- The example stores its input in the `Name` field and returns a `Text` widget.
- `BuildContext.Theme()` supplies the active theme.
- Signal reads in `Build()` subscribe that widget to rebuilds when the value changes.
- Update signals in handlers or setup code rather than during `Build()`.
- `SignalText` and the other [reactive text helpers](presentedtext.md) read changing text during painting.
- A leaf widget that draws its own content also implements `Renderable`.
- A leaf that paints many parts can implement [`PointerMoveHandler`](../focus-keyboard.md#pointer-move-events) to learn the pointer's position within it, and [`PointerShapeProvider`](../styling.md#mouse-pointers) to set the mouse pointer by position.
- `ContainerLayoutBuilder` receives child layout nodes and returns the container layout node.

## Related

- The [layout overview](../layout/index.md) lists containers for arranging child widgets.
