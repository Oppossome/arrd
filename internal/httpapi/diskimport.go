package httpapi

import (
	"context"

	"generic-arr-project/internal/httpapi/apigen"
	"generic-arr-project/internal/library/diskimport"
)

func (h *handlers) GetDiskImport(context.Context, apigen.GetDiskImportRequestObject) (apigen.GetDiskImportResponseObject, error) {
	return apigen.GetDiskImport200JSONResponse(toAPIDiskImport(h.svc.DiskImport.Status())), nil
}

func (h *handlers) ScanDisk(ctx context.Context, req apigen.ScanDiskRequestObject) (apigen.ScanDiskResponseObject, error) {
	out, err := h.svc.DiskImport.Scan(ctx, req.Body.RootFolderID)
	if err != nil {
		return nil, err
	}
	return apigen.ScanDisk202JSONResponse(toAPIDiskImport(out)), nil
}

func (h *handlers) ImportFromDisk(_ context.Context, req apigen.ImportFromDiskRequestObject) (apigen.ImportFromDiskResponseObject, error) {
	picks := mapSlice(req.Body.Items, func(p apigen.DiskImportPick) diskimport.Pick {
		return diskimport.Pick{ItemID: p.ID, TMDBID: p.TMDBID}
	})
	out, err := h.svc.DiskImport.Import(picks, deref(req.Body.GetMissing))
	if err != nil {
		return nil, err
	}
	return apigen.ImportFromDisk202JSONResponse(toAPIDiskImport(out)), nil
}

func toAPIDiskImport(s diskimport.Status) apigen.DiskImport {
	return apigen.DiskImport{
		State:            apigen.DiskImportState(s.State),
		RootFolderID:     s.RootFolderID,
		Done:             s.Done,
		Total:            s.Total,
		Items:            mapSlice(s.Items, toAPIDiskImportItem),
		AlreadyInLibrary: s.AlreadyInLibrary,
		Imported:         s.Imported,
		Problems: mapSlice(s.Problems, func(p diskimport.Problem) apigen.DiskImportProblem {
			return apigen.DiskImportProblem{Path: p.Path, Message: p.Message}
		}),
		Error: optional(s.Error),
	}
}

func toAPIDiskImportItem(i diskimport.Item) apigen.DiskImportItem {
	out := apigen.DiskImportItem{
		ID:        i.ID,
		MediaType: apigen.MediaType(i.MediaType),
		Path:      i.Path,
		Size:      i.Size,
		Quality:   optional(i.Quality),
		Episodes:  optional(i.Episodes),
		Doubt:     optional(i.Doubt),
	}
	if m := i.Match; m != nil {
		out.Match = &apigen.DiskImportMatch{
			TMDBID: m.TMDBID, Title: m.Title, Year: m.Year, LibraryID: m.LibraryID,
			PosterPath: optional(m.PosterPath), BackdropPath: optional(m.BackdropPath),
		}
	}
	return out
}
