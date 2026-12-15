# zagreb-traffic-flow

A small traffic simulator for the streets of Zagreb.

Vehicles follow each other on a circular road using the Intelligent Driver Model. In dense traffic, one braking vehicle can cause a jam that travels backwards.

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

Options: `-vehicles` (default 24), `-seed` (default 1), `-addr` (default `localhost:8080`).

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
