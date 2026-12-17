# zagreb-traffic-flow

A traffic simulator of the whole city of Zagreb: every car, tram and bus on 4,900 km of real roads, at up to about 120 times real time.

It was built around one question: **without which bridge over the Sava does Zagreb struggle the most?** The exact behaviour of traffic is not known, so the answer is tested under many different assumptions instead of one.

In the simulation, it is the bypass bridge at Ivanja Reka: closing it did the most damage in all 24 variants.

| Bridge closed for an hour | Extra vehicle hours, median | 80 % of variants |
| --- | ---: | ---: |
| Ivanja Reka (bypass) | 1,397 | 1,196 to 1,648 |
| Zaprešić (bypass) | 856 | 691 to 1,040 |
| Jankomirski most | 774 | 581 to 992 |
| Jadranski most | 742 | 461 to 997 |
| Most mladosti | 719 | 481 to 898 |
| Domovinski most | 538 | 383 to 658 |
| Most slobode | 227 | 62 to 315 |
| Podsusedski most | 115 | −13 to 262 |

Inside the city there is no clear answer. Jankomirski most was the worst to lose in 14 variants, Jadranski most in 6 and Most mladosti in 4, so the order depends on the assumptions. Differences below about 35 hours are usually chance: that is the median gap between two runs with every bridge open, and the largest was 123.

Every variant draws the time of day, weather, amount of traffic, pedestrians, incidents, traffic light cycle and driver behaviour at random. A trip that is given up counts as half an hour.

## What you can do

- Watch the city from afar or follow single vehicles, pedestrians and traffic lights up close, at any time of day.
- Close any bridge. The same city without the change runs alongside, and roads show where traffic became slower (red) or faster (blue).
- Change the weather, the amount of traffic, pedestrians, breakdowns and crashes, traffic light cycles, public transport and how drivers behave.
- Cause a breakdown or a crash on any road.

The interface is in Croatian.

## Run

Requires Go 1.26+ and Node.js 22.12+. The prepared model of the city is included.

```bash
cd backend
go run .
```

```bash
cd frontend
npm install
npm run dev
```

Open http://localhost:5173 with both running. Backend options: `-addr` (default `localhost:8080`) and `-hour` (time of day at the start, default 7).

## How it works

| Part | Model |
| --- | --- |
| Vehicles | Intelligent Driver Model with different acceleration, length and caution for cars, vans and trucks, in steps of 0.5 s |
| Lanes | Turn lanes from the map, lane changes in advance, merging one by one in slow traffic |
| Junctions | Traffic lights with protected left turns, priority, gaps that shrink with waiting, no entry without room behind |
| Drivers | Random reaction, patience and knowledge of the city. They know usual rush hours, and some follow live traffic |
| Trips | Residents and workplaces by neighbourhood, a daily profile, and traffic at every road into the city |
| Pedestrians | Zebra crossings and turning traffic at lights, busier near homes, shops and schools |
| Public transport | Every ZET tram and bus of a working day by timetable. Trams and buses on the road share lanes with cars |
| Incidents | About 120 breakdowns and 35 crashes a day that block a lane until they are removed |
| Weather | Lower speeds, larger gaps and more crashes in rain, snow and fog |

The simulation is deterministic: the same seed and the same actions give the same result on any number of processor cores.

## Real data and assumptions

Taken from data:

- roads, lanes, turn restrictions, traffic lights, crossings, buildings and land use from OpenStreetMap
- 767,131 residents by city district from the 2021 census, spread by the floor area of buildings
- 1.84 trips per person a day, 37.9 % of them as a driver, from the transport master plan of Zagreb and its region (2020)
- vehicles entering on 10 counted roads from the 2024 traffic counts of Hrvatske ceste
- the ZET timetable (GTFS)

Assumed, because there is no public data:

- traffic light timing, the shape of the day outside the morning rush, and traffic on roads without counters
- how many people each building attracts
- numbers of pedestrians, breakdowns and crashes, and the effect of weather
- the behaviour of individual drivers

Results are useful for comparing situations, not for predicting the traffic on a particular street.

## Structure

- `backend/internal/city` – prepared model of the city
- `backend/internal/prepare` – builds the model and the map from source data
- `backend/internal/traffic` – simulation engine
- `backend/internal/experiment` – closes every bridge under random assumptions
- `backend/internal/server` – runs the simulation for the browser over WebSocket
- `frontend/src/map` – WebGL map
- `frontend/src/ui` – controls and charts

## Test

```bash
cd backend
go test ./...
```

Add `-short` to skip the longer simulations.

## Rebuild the model and the experiment

Only needed after changing the model. Run from `backend`. The download is about 300 MB and is slow, because public servers are shared.

```bash
./cmd/prepare/download.sh
go run ./cmd/prepare
go run ./cmd/learn
go run ./cmd/experiment
```

`learn` repeats the morning rush until drivers know which roads are usually slow. `experiment` takes about three minutes per variant on eight cores.

## Data sources

- Map data © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright), [Open Database License](https://opendatacommons.org/licenses/odbl/). The prepared model and map are derived from it and available under the same license.
- Timetable: [Zagrebački električni tramvaj](https://www.zet.hr/)
- Traffic counts: [Hrvatske ceste, 2024](https://data.gov.hr/ckan/hr/dataset/brojenje-prometa-na-cestama-republike-hrvatske-godine-2024), [Open License](https://data.gov.hr/otvorena-dozvola)
