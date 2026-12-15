# zagreb-traffic-flow

A small traffic simulator for the streets of Zagreb.

The `zagreb` scenario shows the roads of the city centre. In the `ring` scenario, vehicles follow each other on a circular road using the Intelligent Driver Model. In dense traffic, one braking vehicle can cause a jam that travels backwards.

## Structure

- `backend` – simulation engine (Go)
- `frontend` – visualization (React, TypeScript)

## Run

Requires Go 1.26+ and Node.js 22.12+.

Backend:

```bash
cd backend
go run .
```

Options: `-scenario` (`ring` or `zagreb`, default `ring`), `-vehicles` (default 24), `-seed` (default 1), `-addr` (default `localhost:8080`).

Frontend:

```bash
cd frontend
npm install
npm run dev
```

Open http://localhost:5173 with both running.

## Test

```bash
cd backend
go test ./...
```

## Map data

Road data in `backend/internal/scenario/zagreb.json` is © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright), available under the [Open Database License](https://opendatacommons.org/licenses/odbl/). The query used is in `zagreb.overpassql`.
