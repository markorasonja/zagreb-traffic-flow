# zagreb-traffic-flow

A small traffic simulator for the streets of Zagreb.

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
