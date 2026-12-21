package main

import (
	"context"
	"image"
	"slices"
	"strings"
	"unicode/utf8"
)

const collectionsPerPage = 5
const collectionMembersPerPage = 6

var (
	shelfOrganize = image.Rect(388, 207, 790, 296)
	newCollection = image.Rect(790, 498, right, 604)
	statusButtons = [...]image.Rectangle{
		image.Rect(margin, 224, 616, 328),
		image.Rect(648, 224, right, 328),
		image.Rect(margin, 346, 616, 450),
		image.Rect(648, 346, right, 450),
	}
)

type shelfOrganization struct {
	page, selected, membersPage int
	name, notice                string
	keyboard                    keyboard
}

func (s *shelf) organizationLabel(labels words) string {
	if s.collectionFilter != "" {
		return s.collectionFilter
	}
	if s.statusFilter != shelfAll {
		return shelfStatusLabel(labels, s.statusFilter)
	}
	return shelfText(labels, "Organizar", "Organize", "Organizar")
}

func collectionRow(slot int) image.Rectangle {
	top := 626 + slot*145
	return image.Rect(margin, top, right, top+134)
}

func collectionMembershipButton(row image.Rectangle) image.Rectangle {
	return image.Rect(row.Max.X-266, row.Min.Y+8, row.Max.X, row.Max.Y-8)
}

func (r *reader) openShelfOrganization(ctx context.Context) error {
	r.cancelBookOpen()
	r.shelfOrganization = shelfOrganization{}
	r.settings = settingsShelfOrganization
	return r.show(ctx, true)
}

func (r *reader) collectionNavigation(canvas *image.Gray, page, perPage, count int) {
	style := r.listTypography()
	footer(canvas, style, r.labels.lighting.back, false)
	if page > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, false)
	}
	if (page+1)*perPage < count {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, false)
	}
}

func (r *reader) shelfOrganizationCanvas() *image.Gray {
	canvas, style := blank(), r.listTypography()
	s := r.shelf
	paintSettingsHeader(canvas, style, r.pairingText("Organizar biblioteca", "Organize library", "Organizar biblioteca"))
	for i, area := range statusButtons {
		label := shelfStatusLabel(r.labels, shelfStatus(i))
		if s.collectionFilter == "" && s.statusFilter == shelfStatus(i) {
			selectedButton(canvas, style.ui, area, label, false)
		} else {
			centeredButton(canvas, style.ui, area, label, false)
		}
	}
	write(canvas, style.shelfHeading, margin, 574, r.pairingText("Coleções", "Collections", "Colecciones"), ink)
	centeredButton(canvas, style.ui, newCollection, r.pairingText("Nova coleção", "New collection", "Nueva colección"), false)
	start := r.shelfOrganization.page * collectionsPerPage
	for slot, collection := range s.collections[start:min(start+collectionsPerPage, len(s.collections))] {
		row := collectionRow(slot)
		button := collectionMembershipButton(row)
		name := ellipsis(style.action, collection.Name, button.Min.X-row.Min.X-24)
		write(canvas, style.action, row.Min.X, centeredBaseline(style.action, row), name, ink)
		centeredButton(canvas, style.ui, button, r.pairingText("Livros", "Books", "Libros"), false)
		paintSettingsRowRule(canvas, row)
	}
	if len(s.collections) == 0 {
		write(canvas, style.detail, margin, 686, r.pairingText("Nenhuma coleção criada.", "No collections yet.", "Todavía no hay colecciones."), muted)
	}
	r.collectionNavigation(canvas, r.shelfOrganization.page, collectionsPerPage, len(s.collections))
	return canvas
}

func (r *reader) touchShelfOrganization(ctx context.Context, point image.Point) error {
	s, view := r.shelf, &r.shelfOrganization
	switch {
	case point.In(footerArea):
		r.settings = settingsClosed
		return r.show(ctx, true)
	case point.In(newCollection):
		view.name, view.notice, view.keyboard = "", "", keyboard{}
		r.settings = settingsCollectionName
		return r.show(ctx, true)
	case point.In(chaptersPrevious) && view.page > 0:
		view.page--
		return r.show(ctx, false)
	case point.In(chaptersNext) && (view.page+1)*collectionsPerPage < len(s.collections):
		view.page++
		return r.show(ctx, false)
	}
	for i, area := range statusButtons {
		if point.In(area) {
			s.setShelfFilter(shelfStatus(i), "")
			r.settings = settingsClosed
			return r.show(ctx, true)
		}
	}
	start := view.page * collectionsPerPage
	for i := start; i < min(start+collectionsPerPage, len(s.collections)); i++ {
		row := collectionRow(i - start)
		if !point.In(row) {
			continue
		}
		if point.In(collectionMembershipButton(row)) {
			view.selected, view.membersPage, view.notice = i, 0, ""
			r.settings = settingsCollectionMembers
		} else {
			s.setShelfFilter(shelfAll, s.collections[i].Name)
			r.settings = settingsClosed
		}
		return r.show(ctx, true)
	}
	return nil
}

func (r *reader) collectionNameCanvas() *image.Gray {
	canvas, style := blank(), r.style
	view := r.shelfOrganization
	paintSettingsHeader(canvas, style, r.pairingText("Nova coleção", "New collection", "Nueva colección"))
	roundedAction(canvas, keyboardInput, 8, ink)
	roundedAction(canvas, keyboardInput.Inset(3), 5, white)
	write(canvas, style.action, margin+24, centeredBaseline(style.action, keyboardInput),
		ellipsis(style.action, view.name, keyboardInput.Dx()-48), ink)
	paintSettingsText(canvas, style, view.notice, margin, 523, right-margin)
	view.keyboard.paint(canvas, style, r.wifiJoinWords().space, image.Rectangle{})
	primaryButton(canvas, style.action, keyboardSubmit, r.pairingText("Criar coleção", "Create collection", "Crear colección"), false)
	footer(canvas, style, r.labels.lighting.back, false)
	return canvas
}

func (r *reader) touchCollectionName(ctx context.Context, point image.Point) error {
	view := &r.shelfOrganization
	key, char := view.keyboard.keyAt(point)
	view.notice = ""
	switch {
	case point.In(footerArea):
		r.settings = settingsShelfOrganization
		return r.show(ctx, true)
	case point.In(keyboardSubmit):
		return r.createShelfCollection(ctx)
	case key == keyErase:
		_, size := utf8.DecodeLastRuneInString(view.name)
		view.name = view.name[:len(view.name)-size]
	case key == keyShift:
		view.keyboard.upper = !view.keyboard.upper
	case key == keySymbols:
		view.keyboard.symbols = !view.keyboard.symbols
	default:
		if key == keySpace {
			char = ' '
		}
		if char == 0 || utf8.RuneCountInString(view.name) >= 40 {
			return nil
		}
		view.name += string(char)
	}
	return r.show(ctx, false)
}

func (r *reader) createShelfCollection(ctx context.Context) error {
	s, view := r.shelf, &r.shelfOrganization
	name := strings.Join(strings.Fields(view.name), " ")
	switch {
	case strings.TrimSpace(shelfSearchText(name)) == "":
		view.notice = r.pairingText("Digite um nome para a coleção.", "Enter a name for the collection.", "Escribe un nombre para la colección.")
	case s.collectionNamed(name) >= 0:
		view.notice = r.pairingText("Já existe uma coleção com esse nome.", "A collection already has this name.", "Ya existe una colección con este nombre.")
	default:
		next := append(slices.Clone(s.collections), localCollection{Name: name})
		if err := s.saveCollections(next); err != nil {
			view.notice = r.collectionSaveError()
		} else {
			view.selected, view.membersPage = len(next)-1, 0
			view.page = view.selected / collectionsPerPage
			s.setShelfFilter(shelfAll, name)
			r.settings = settingsCollectionMembers
			return r.show(ctx, true)
		}
	}
	return r.show(ctx, false)
}

func (r *reader) collectionMembersCanvas() *image.Gray {
	canvas, style := blank(), r.listTypography()
	s, view := r.shelf, r.shelfOrganization
	collection := s.collections[view.selected]
	title := ellipsis(style.ui, collection.Name, 420)
	paintSettingsHeader(canvas, style, title)
	start := view.membersPage * collectionMembersPerPage
	for i := start; i < min(start+collectionMembersPerPage, len(s.books)); i++ {
		book := s.books[i]
		paintSettingsSwitch(canvas, style, r.chapterListRow(i-start), book.title, iconReading,
			slices.Contains(collection.Books, book.collectionKey), true, image.Rectangle{})
	}
	paintSettingsText(canvas, style, view.notice, margin, 1410, right-margin)
	r.collectionNavigation(canvas, view.membersPage, collectionMembersPerPage, len(s.books))
	return canvas
}

func (r *reader) collectionSaveError() string {
	return r.pairingText("Não foi possível salvar a coleção.", "Could not save the collection.", "No se pudo guardar la colección.")
}

func (r *reader) touchCollectionMembers(ctx context.Context, point image.Point) error {
	s, view := r.shelf, &r.shelfOrganization
	start := view.membersPage * collectionMembersPerPage
	switch {
	case point.In(footerArea):
		r.settings = settingsShelfOrganization
		return r.show(ctx, true)
	case point.In(chaptersPrevious) && view.membersPage > 0:
		view.membersPage--
		return r.show(ctx, false)
	case point.In(chaptersNext) && start+collectionMembersPerPage < len(s.books):
		view.membersPage++
		return r.show(ctx, false)
	}
	for i := start; i < min(start+collectionMembersPerPage, len(s.books)); i++ {
		if !point.In(r.chapterListRow(i - start)) {
			continue
		}
		view.notice = ""
		if err := s.toggleCollectionBook(view.selected, s.books[i]); err != nil {
			view.notice = r.collectionSaveError()
		}
		return r.show(ctx, false)
	}
	return nil
}
