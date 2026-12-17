import type { StateMessage } from "../api";
import { formatNumber, formatSigned } from "../format";

type Props = { state: StateMessage; twin: NonNullable<StateMessage["twin"]>; onEnd: () => void };

/** Comparison shows the effect of the user's changes. */
export function Comparison({ state, twin, onEnd }: Props) {
  const minutes = (state.time - twin.start) / 60;
  const extra = state.totals.spent - twin.totals.spent;
  const abandoned = state.totals.abandoned - twin.totals.abandoned;
  const arrived = state.totals.arrived - twin.totals.arrived;
  return (
    <div className="comparison">
      <strong className="hero">{formatSigned(extra)} h</strong>
      <p>
        ukupno vrijeme svih vozila u odnosu na isti promet bez promjene, nakon {formatNumber(minutes)} min
      </p>
      <dl>
        <dt>Završene vožnje</dt>
        <dd>{formatSigned(arrived)}</dd>
        <dt>Odustali vozači</dt>
        <dd>{formatSigned(abandoned)}</dd>
      </dl>
      <button className="quiet" onClick={onEnd}>
        Otvori mostove i završi usporedbu
      </button>
    </div>
  );
}
