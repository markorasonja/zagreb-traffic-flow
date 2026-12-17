#!/bin/sh
# Downloads the source data for cmd/prepare into backend/data. Servers are shared, so requests are slow on purpose.
set -eu
cd "$(dirname "$0")/../.."
mkdir -p data && cd data

area="45.720,15.780,45.910,16.160"
agent="zagreb-traffic-flow-import/1.0"

overpass() {
  [ -s "$1.json" ] && return
  for wait in 15 30 60 120 240; do
    if curl -fsS -m 500 -A "$agent" -o "$1.part" --data-urlencode "data=[out:json][timeout:400];$2" https://overpass-api.de/api/interpreter; then
      mv "$1.part" "$1.json"
      echo "$1"
      sleep 5
      return
    fi
    sleep "$wait"
  done
  echo "could not download $1" >&2
  exit 1
}

overpass roads "way[highway~'^(motorway|trunk|primary|secondary|tertiary|unclassified|residential|living_street)(_link)?$']($area);out body;>;out body qt;"
overpass turns "relation[type=restriction]($area);out body;"
overpass rail "way[railway~'^(tram|rail|light_rail|funicular)$']($area);out geom;"
overpass admin "relation[boundary=administrative][admin_level~'^(9|10)$']($area);out geom;"
overpass pois "(nwr[amenity~'^(school|university|college|hospital|clinic|kindergarten|townhall|courthouse|marketplace|theatre|cinema)$']($area);nwr[shop]($area);nwr[office]($area);node[place~'^(suburb|quarter|neighbourhood|town|village|city)$']($area););out center tags;"
land="^(forest|grass|meadow|cemetery|industrial|commercial|retail|railway|residential)$"
leisure="^(park|garden|pitch|golf_course|sports_centre|nature_reserve|stadium)$"
overpass areas "(way[natural~'^(water|wood)$']($area);relation[natural~'^(water|wood)$']($area);way[landuse~'$land']($area);relation[landuse~'$land']($area);way[leisure~'$leisure']($area);relation[leisure~'$leisure']($area);way[waterway=riverbank]($area););out geom;"

# Buildings are split into parts, as one request would be too large.
part=0
for south in 45.7200 45.7675 45.8150 45.8625; do
  north=$(echo "$south + 0.0475" | bc)
  for west in 15.780 15.820 15.905 15.990 16.075; do
    east=$(echo "$west + 0.085" | bc)
    [ "$west" = 15.780 ] && east=15.820
    overpass "b$part" "way[building]($south,$west,$north,$east);out geom tags;"
    part=$((part + 1))
  done
done

curl -fsSL -A "$agent" -o gtfs.zip https://www.zet.hr/gtfs-scheduled/latest
unzip -oq gtfs.zip -d gtfs
