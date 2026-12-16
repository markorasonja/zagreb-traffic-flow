# zagreb-traffic-flow

A small traffic simulator for the streets of Zagreb.

Vehicles drive through the real road network of the city centre and follow each other using the Intelligent Driver Model. Trips start and end on random roads and take the route with the shortest driving time without traffic. At intersections, vehicles give way to others by road priority, signs and the priority to the right, and enter only when there is room behind.

Intersections with traffic lights in the map data use a fixed cycle: 30 s green, 3 s yellow and 2 s red for everyone, in two phases. These times are assumptions, not the real signal plans of Zagreb.

The page shows the average speed, the number of vehicles and the average delay per trip compared to driving at the speed limit without stops.

In the `ring` scenario, vehicles drive on a circular road. In dense traffic, one braking vehicle can cause a jam that travels backwards.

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

Options: `-scenario` (`zagreb` or `ring`, default `zagreb`), `-rate` (trips per hour in `zagreb`, default 1500), `-vehicles` (in `ring`, default 24), `-seed` (default 1), `-addr` (default `localhost:8080`).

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
