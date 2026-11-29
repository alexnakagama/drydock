package views

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/moby/moby/api/types/image"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// imageBulkTimeout bounds a bulk image delete, which removes the marked
// references one by one; the default action timeout is sized for one.
const imageBulkTimeout = 5 * time.Minute

var (
	// errImageGone reports that a reference, or its image, no longer
	// exists.
	errImageGone = errors.New("image no longer exists")
	// errImageStepSkipped reports a step left out because an earlier step
	// of the same image failed: the plan of the rest of the group no
	// longer holds.
	errImageStepSkipped = errors.New("skipped after an earlier failure of the same image")
)

// imageStep is one marked image row of a bulk delete, planned against the
// references its image will have when the step runs.
type imageStep struct {
	row imageRow
	// group indexes the step's image among the planned groups.
	group int
	// before are the references the image must have when the step runs:
	// the snapshot's for the first step of a group, and what the earlier
	// steps leave for the others.
	before []string
	// after are the references left once the step is done (see
	// remainingRefs); empty means the step removes the image.
	after []string
}

// untagOnly reports whether the step only removes a reference and leaves
// the image.
func (s imageStep) untagOnly() bool { return len(s.after) > 0 }

// imageRefs returns img's references, its tags then its digests, as
// imageTags and imageDigests clean them up.
func imageRefs(img image.Summary) []string {
	return append(imageTags(img), imageDigests(img)...)
}

// sameRefs reports whether a and b hold the same references, whatever
// their order.
func sameRefs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// withRefs returns img with its tags and digests replaced by refs.
func withRefs(img image.Summary, refs []string) image.Summary {
	img.RepoTags, img.RepoDigests = nil, nil
	for _, r := range refs {
		if strings.Contains(r, "@") {
			img.RepoDigests = append(img.RepoDigests, r)
		} else {
			img.RepoTags = append(img.RepoTags, r)
		}
	}
	return img
}

// planImageDelete plans the removal of rows, the listed marked image rows
// in the view's order (spec "Bulk delete images").
//
// Removing several references of one image one by one changes what each
// removal does: once nginx:1.27 is untagged, nginx:latest is the last tag
// and removing it removes the image. So rows are grouped by image ID, the
// groups ordered by their first row, and each step of a group is planned
// against the references the earlier steps leave, following the engine's
// rules (see remainingRefs). Each step then knows the references its image
// must have when it runs, and whether it only untags or removes the image.
func planImageDelete(rows []imageRow) []imageStep {
	var (
		order []string
		byID  = make(map[string][]imageRow)
	)
	for _, r := range rows {
		if _, ok := byID[r.img.ID]; !ok {
			order = append(order, r.img.ID)
		}
		byID[r.img.ID] = append(byID[r.img.ID], r)
	}
	steps := make([]imageStep, 0, len(rows))
	for g, id := range order {
		group := byID[id]
		cur := group[0].img
		for _, r := range group {
			planned := r
			planned.img = cur
			before := imageRefs(cur)
			after := remainingRefs(planned)
			steps = append(steps, imageStep{row: r, group: g, before: before, after: after})
			cur = withRefs(cur, after)
		}
	}
	return steps
}

// removeImageStep carries out one planned step, removing s.row.ref without
// force (an image in use is refused by the engine) and with its untagged
// parents.
//
// The dialog described the image as the snapshot had it, so the reference
// is inspected first, by ID for a row addressed by ID: if it now points to
// another image, or the image's references are not the ones the plan
// expects (another client tagged or untagged it), the step fails without
// removing anything, since it could now do something the dialog did not
// say. A reference or image that no longer exists, for example a parent
// image an earlier group's removal pruned, is reported as errImageGone
// (wrapped).
func removeImageStep(ctx context.Context, svc docker.Service, s imageStep) error {
	ref, id := s.row.ref, s.row.img.ID
	cur, err := svc.ImageInspect(ctx, ref)
	if docker.IsNotFound(err) {
		return fmt.Errorf("%w: %w", errImageGone, err)
	}
	if err != nil {
		return err
	}
	if cur.Image.ID != id {
		return fmt.Errorf("%s now refers to a different image; nothing was removed, check and retry", shortRef(ref))
	}
	now := image.Summary{RepoTags: cur.Image.RepoTags, RepoDigests: cur.Image.RepoDigests}
	if !sameRefs(imageRefs(now), s.before) {
		return fmt.Errorf("the references of %s changed; nothing was removed, check and retry", shortRef(ref))
	}
	_, err = svc.ImageRemove(ctx, ref, docker.ImageRemoveOptions{Force: false, PruneChildren: true})
	if docker.IsNotFound(err) {
		return fmt.Errorf("%w: %w", errImageGone, err)
	}
	return err
}

// imageStepRemoval runs planned steps one by one with removeImageStep. Once
// a step of an image fails, the image's later steps are skipped: they were
// planned on references that step was meant to leave. Steps run in order
// on one goroutine, so failed needs no lock.
func imageStepRemoval(svc docker.Service) removal[imageStep] {
	failed := make(map[int]bool)
	return removal[imageStep]{
		name: func(s imageStep) string { return s.row.name() },
		remove: func(ctx context.Context, s imageStep) error {
			if failed[s.group] {
				return errImageStepSkipped
			}
			err := removeImageStep(ctx, svc, s)
			if err != nil && !errors.Is(err, errImageGone) && ctx.Err() == nil {
				failed[s.group] = true
			}
			return err
		},
		gone: errImageGone,
		skip: errImageStepSkipped,
		noun: [2]string{"image", "images"},
	}
}

// markedImages returns the image rows of marked, the listed marked rows,
// as of the current snapshot and in the view's order. A row missing from
// shown is left out rather than acted on from stale data.
func (v *imagesView) markedImages(marked []components.Row) []imageRow {
	rows := make([]imageRow, 0, len(marked))
	for _, m := range marked {
		if r, ok := v.shown[m.Key]; ok {
			rows = append(rows, r)
		}
	}
	return rows
}

// confirmBulkDelete asks once before removing the listed marked image rows
// (spec "Bulk delete images"). The dialog lists them (see bulkBody), says
// which are only untagged because their image keeps references that are
// not marked, which images are used by a container and will be refused by
// the engine, and how many images are removed. Confirmed, the planned steps run one
// after another (see planImageDelete and removeImageStep), carrying on
// past failures, under imageBulkTimeout.
func (v *imagesView) confirmBulkDelete(marked []components.Row) tea.Cmd {
	steps := planImageDelete(v.markedImages(marked))
	if len(steps) == 0 {
		return ui.Error("delete: the marked images are no longer listed")
	}
	lines := make([]string, len(steps))
	var (
		untag, inUse []string
		removed      int
		size         int64
	)
	// A group's outcome is that of its last step: the image keeps other
	// references and its marked ones are only untagged, or it is removed,
	// which the engine refuses while a container uses it.
	last := make(map[int]imageStep, len(steps))
	for i, s := range steps {
		lines[i] = "  " + s.row.name() + "  " + store.ShortID(s.row.img.ID)
		last[s.group] = s
	}
	for _, s := range steps {
		l := last[s.group]
		switch {
		case l.untagOnly():
			untag = append(untag, s.row.name())
		case s.row.key() != l.row.key():
			// An earlier step of an image the group removes.
		case v.snap.ImageUseCount(s.row.img.ID) > 0:
			inUse = append(inUse, s.row.name())
		default:
			removed++
			size += max(s.row.img.Size, 0)
		}
	}
	var notes []string
	switch len(untag) {
	case 0:
	case 1:
		notes = append(notes, untag[0]+" is only untagged; its image keeps other references.")
	default:
		notes = append(notes, fmt.Sprintf("%d are only untagged; their images keep other references: %s.", len(untag), listNames(untag)))
	}
	switch len(inUse) {
	case 0:
	case 1:
		notes = append(notes, inUse[0]+" is used by a container; the engine will refuse to remove its image.")
	default:
		notes = append(notes, fmt.Sprintf("%d are used by containers; the engine will refuse to remove their images: %s.", len(inUse), listNames(inUse)))
	}
	if removed > 0 {
		notes = append(notes, fmt.Sprintf("%s (%s) will be removed, with any untagged parent images.",
			plural(removed, "image", "images"), humanSize(size)))
	}
	body := bulkDialogBody(notes, lines)
	what := plural(len(steps), "image", "images")
	return ui.Confirm("Delete "+what+"?", body,
		ui.Track("deleting "+what, v.st.ActionWith("delete "+what, imageBulkTimeout,
			func(ctx context.Context, svc docker.Service) (string, error) {
				return imageStepRemoval(svc).run(ctx, steps)
			})))
}
