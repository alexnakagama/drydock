# Spec Delta

## MODIFIED Requirements

### Requirement: Toggle dangling images
The images view SHALL hide dangling images (images with no tags) by default and show them when the user presses `a`, indicating the current mode in the header. It SHALL start in the mode last chosen with `a` in the images view, as the saved-preferences capability specifies, and hide dangling images when none was saved.

#### Scenario: Show dangling images
- **WHEN** the user presses `a` in the images view
- **THEN** dangling images appear as `<none>:<none>` rows and the header indicates "all"

#### Scenario: Starts in the saved mode
- **WHEN** the user last chose to show dangling images with `a`, in this run or an earlier one, and the images view is opened
- **THEN** dangling images are listed and the header indicates "all"
