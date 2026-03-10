# HTMX Dialog Close + Toast + Page Refresh Pattern

A clean pattern for handling CRUD operations with dialogs using HTMX, templui components, and toast notifications.

## Overview

When a user submits a form inside a dialog:
1. HTMX sends the request
2. Server returns toast HTML + `HX-Trigger` header
3. Toast appears in `#toast-container`
4. HTMX fires custom event based on `HX-Trigger`
5. JavaScript listener closes dialog and refreshes page

## Implementation

### 1. Toast Handler (Go/Fiber)

```go
// internal/handler/toast.go

// ToastSuccess - basic success toast (no page refresh)
func ToastSuccess(c *fiber.Ctx, title, message string) error {
    c.Set("Content-Type", "text/html")
    c.Set("HX-Trigger", "showSuccessToast")
    return toast.Toast(toast.Props{
        Title:         title,
        Description:   message,
        Variant:       toast.VariantSuccess,
        Position:      toast.PositionTopRight,
        Duration:      4000,
        Dismissible:   true,
        ShowIndicator: true,
        Icon:          true,
    }).Render(c.Context(), c.Response().BodyWriter())
}

// ToastSuccessWithRefresh - closes dialogs and refreshes page
func ToastSuccessWithRefresh(c *fiber.Ctx, title, message string) error {
    c.Set("Content-Type", "text/html")
    c.Set("HX-Trigger", "closeDialogAndRefresh")
    return toast.Toast(toast.Props{
        Title:         title,
        Description:   message,
        Variant:       toast.VariantSuccess,
        Position:      toast.PositionTopRight,
        Duration:      4000,
        Dismissible:   true,
        ShowIndicator: true,
        Icon:          true,
    }).Render(c.Context(), c.Response().BodyWriter())
}

// ToastError - error toast (no refresh, dialog stays open)
func ToastError(c *fiber.Ctx, title, message string) error {
    c.Set("Content-Type", "text/html")
    // No HX-Trigger - dialog stays open for user to fix errors
    return toast.Toast(toast.Props{
        Title:         title,
        Description:   message,
        Variant:       toast.VariantError,
        Position:      toast.PositionTopRight,
        Duration:      5000,
        Dismissible:   true,
        ShowIndicator: true,
        Icon:          true,
    }).Render(c.Context(), c.Response().BodyWriter())
}
```

### 2. API Handler Usage

```go
// internal/handler/resource.go

func CreateResource(c *fiber.Ctx) error {
    var req CreateRequest
    if err := c.BodyParser(&req); err != nil {
        return ToastError(c, "Error", "Invalid request body")
    }

    if req.Name == "" {
        return ToastError(c, "Error", "Name is required")
    }

    // ... create resource ...

    // Use ToastSuccessWithRefresh to close dialog and refresh
    return ToastSuccessWithRefresh(c, "Success", "Resource created successfully")
}
```

### 3. Templ Form (inside dialog)

```templ
@dialog.Dialog(dialog.Props{ID: "create-dialog"}) {
    @dialog.Content(dialog.ContentProps{Class: "max-w-md"}) {
        @dialog.Header() {
            @dialog.Title() { Create Resource }
        }
        <form 
            hx-post="/api/resources" 
            hx-target="#toast-container" 
            hx-swap="innerHTML"
            class="space-y-4"
        >
            // form fields...
            @dialog.Footer() {
                @dialog.Close() {
                    @button.Button(button.Props{Variant: button.VariantOutline}) { Cancel }
                }
                @button.Button(button.Props{Type: "submit"}) { Create }
            }
        </form>
    }
}
```

### 4. Event Listener Script (add once per page)

```templ
<!-- Add at end of page component -->
<script>
    document.body.addEventListener('closeDialogAndRefresh', function() {
        // Close all open templui dialogs
        if (window.tui && window.tui.dialog) {
            document.querySelectorAll('[data-tui-dialog-content][data-tui-dialog-open="true"]').forEach(function(dialog) {
                var instanceId = dialog.getAttribute('data-dialog-instance');
                if (instanceId) {
                    window.tui.dialog.close(instanceId);
                }
            });
        }
        // Refresh page after delay (let toast show)
        setTimeout(function() {
            window.location.reload();
        }, 1000);
    });
</script>
```

### 5. Layout Toast Container

```templ
// internal/view/layouts/dashboard.templ

<body>
    // ... page content ...
    
    <!-- Toast container for HTMX responses -->
    <div id="toast-container"></div>
</body>
```

## Key Points

1. **HX-Trigger Header**: Server sends `HX-Trigger: closeDialogAndRefresh` on success
2. **No inline JS**: Forms don't need `hx-on::after-request` - cleaner templates
3. **Error handling**: `ToastError` doesn't set `HX-Trigger`, so dialog stays open
4. **templui dialog**: Uses `window.tui.dialog.close(instanceId)` to close
5. **Delay before refresh**: 1 second delay lets user see the success toast

## Flow Diagram

```
User clicks Submit
       ↓
HTMX POST to /api/resource
       ↓
Server processes request
       ↓
   ┌───┴───┐
   ↓       ↓
Success  Error
   ↓       ↓
ToastSuccessWithRefresh    ToastError
   ↓       ↓
HX-Trigger: closeDialogAndRefresh    (no trigger)
   ↓       ↓
Event fires on body    Dialog stays open
   ↓       ↓
Close dialog + reload    User fixes error
```

## Files Reference

- `internal/handler/toast.go` - Toast helper functions
- `internal/view/shared/toast/toast.templ` - Toast component (templui)
- `internal/view/shared/dialog/dialog.templ` - Dialog component (templui)
- `internal/view/layouts/dashboard.templ` - Layout with `#toast-container`
