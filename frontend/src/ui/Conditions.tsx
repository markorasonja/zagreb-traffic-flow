import { useState } from "react";
import type { Settings, Weather } from "../api";

const WEATHER: [Weather, string][] = [
  ["dry", "Suho"],
  ["rain", "Kiša"],
  ["snow", "Snijeg"],
  ["fog", "Magla"],
];

type NumberKey = "demand" | "pedestrians" | "incidents" | "cycle" | "informed" | "caution";
type Slider = { key: NumberKey; label: string; min: number; max: number; step: number; show: (value: number) => string };

const percent = (value: number) => `${Math.round(value * 100)} %`;
const times = (value: number) => (value === 0 ? "nema" : `${value.toLocaleString("hr-HR")}×`);

const SLIDERS: Slider[] = [
  { key: "demand", label: "Količina prometa", min: 0.1, max: 1.6, step: 0.05, show: percent },
  { key: "pedestrians", label: "Pješaci na prijelazima", min: 0, max: 4, step: 0.25, show: times },
  { key: "incidents", label: "Kvarovi i nesreće", min: 0, max: 10, step: 0.5, show: times },
  { key: "cycle", label: "Ciklus semafora", min: 50, max: 150, step: 5, show: (value) => `${value} s` },
  { key: "informed", label: "Vozači s navigacijom", min: 0, max: 1, step: 0.05, show: percent },
  { key: "caution", label: "Razmak među vozilima", min: 0.7, max: 1.6, step: 0.05, show: percent },
];

export const DEFAULTS: Settings = {
  demand: 1,
  weather: "dry",
  pedestrians: 1,
  incidents: 1,
  transit: true,
  cycle: 90,
  informed: 0.4,
  caution: 1,
};

type Props = { settings: Settings; onChange: (settings: Settings) => void };

export function Conditions({ settings, onChange }: Props) {
  return (
    <>
      <div className="segments" role="group" aria-label="Vrijeme">
        {WEATHER.map(([weather, label]) => (
          <button
            key={weather}
            aria-pressed={settings.weather === weather}
            onClick={() => onChange({ ...settings, weather })}
          >
            {label}
          </button>
        ))}
      </div>
      {SLIDERS.map((slider) => (
        <SettingSlider
          key={slider.key}
          slider={slider}
          value={settings[slider.key]}
          onChange={(value) => onChange({ ...settings, [slider.key]: value })}
        />
      ))}
      <label className="check">
        <input
          type="checkbox"
          checked={settings.transit}
          onChange={(event) => onChange({ ...settings, transit: event.target.checked })}
        />
        Voze tramvaji i autobusi ZET-a
      </label>
      <button className="quiet" onClick={() => onChange(DEFAULTS)}>
        Uobičajeni radni dan
      </button>
    </>
  );
}

type SliderProps = { slider: Slider; value: number; onChange: (value: number) => void };

function SettingSlider({ slider, value, onChange }: SliderProps) {
  // The dragged value is shown until the simulation confirms it.
  const [dragged, setDragged] = useState<number | null>(null);
  const shown = dragged ?? value;
  const finish = () => {
    if (dragged !== null) onChange(dragged);
    setDragged(null);
  };
  return (
    <label className="slider">
      <span>{slider.label}</span>
      <output>{slider.show(shown)}</output>
      <input
        type="range"
        min={slider.min}
        max={slider.max}
        step={slider.step}
        value={shown}
        onChange={(event) => setDragged(Number(event.target.value))}
        onPointerUp={finish}
        onKeyUp={finish}
        onBlur={finish}
      />
    </label>
  );
}
