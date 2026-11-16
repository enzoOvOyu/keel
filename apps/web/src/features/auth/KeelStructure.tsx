// Adapted from enzoOvOyu/keel web/src/components/KeelStructure.tsx, per the requested reference.
import { useId } from "react";
import "./login-art.css";

// 船尾保留独立横截面，船首上扬；三条纵向曲线共用参数以保证肋架连续相接。
type Point = [number, number];
const far: Point[] = [
  [78, 111],
  [188, 58],
  [408, 23],
  [534, 62],
];
const near: Point[] = [
  [142, 165],
  [246, 222],
  [449, 167],
  [534, 62],
];
const keel: Point[] = [
  [115, 199],
  [245, 277],
  [444, 227],
  [519, 112],
];
function point(points: Point[], t: number): Point {
  const a = 1 - t;
  return [0, 1].map(
    (axis) =>
      a ** 3 * points[0][axis] +
      3 * a ** 2 * t * points[1][axis] +
      3 * a * t ** 2 * points[2][axis] +
      t ** 3 * points[3][axis],
  ) as Point;
}
function curve(points: Point[]) {
  return `M${points[0]} C${points[1]} ${points[2]} ${points[3]}`;
}
function frame(t: number) {
  const f = point(far, t),
    n = point(near, t),
    k = point(keel, t);
  return `M${f} C${f[0] + 3},${f[1] + (k[1] - f[1]) * 0.7} ${k[0] - 23},${k[1] - 3} ${k} C${k[0] + 19},${k[1] + 2} ${n[0] - 4},${n[1] + (k[1] - n[1]) * 0.6} ${n}`;
}
const ribs = Array.from({ length: 10 }, (_, i) => frame((i + 1) / 12));
const transom = frame(0);
function stringer(side: Point[]) {
  return curve(
    side.map(
      (p, i) =>
        [
          p[0] * 0.45 + keel[i][0] * 0.55,
          p[1] * 0.45 + keel[i][1] * 0.55,
        ] as Point,
    ),
  );
}

export function KeelStructure() {
  const gradient = useId();
  return (
    <div className="login-keel-art keel-diagram" aria-hidden="true">
      <div className="diagram-grid" />
      <svg
        className="hull-structure"
        viewBox="0 0 600 280"
        fill="none"
        focusable="false"
      >
        <defs>
          <linearGradient
            id={gradient}
            x1="115"
            y1="199"
            x2="534"
            y2="62"
            gradientUnits="userSpaceOnUse"
          >
            <stop stopColor="var(--sidebar-ring)" />
            <stop offset="1" stopColor="var(--brand-highlight)" />
          </linearGradient>
        </defs>
        <path className="hull-shadow" d={curve(keel)} />
        <path className="hull-gunwale hull-far" d={curve(far)} />
        <g className="hull-stringers">
          <path d={stringer(far)} />
          <path d={stringer(near)} />
        </g>
        <g className="hull-ribs">
          {ribs.map((d, index) => (
            <path key={index} d={d} />
          ))}
        </g>
        <path className="hull-transom" d={transom} />
        <path className="hull-transom" d={`M${far[0]} L${near[0]}`} />
        <path className="hull-gunwale" d={curve(near)} />
        <path className="hull-gunwale-light" d={curve(near)} pathLength="100" />
        <path
          className="hull-keel"
          d={curve(keel)}
          stroke={`url(#${gradient})`}
        />
        <g className="hull-rib-light" stroke={`url(#${gradient})`}>
          {ribs.map((d, index) => (
            <path
              key={index}
              d={d}
              pathLength="100"
              style={{ animationDelay: `${1.2 + index * 0.18}s` }}
            />
          ))}
        </g>
        <path
          className="hull-keel-build"
          d={curve(keel)}
          pathLength="100"
          stroke={`url(#${gradient})`}
        />
        <path className="hull-keel-light" d={curve(keel)} pathLength="100" />
        <path
          className="hull-stem"
          d="M519 112 Q534 88 534 62 L537 49"
          stroke={`url(#${gradient})`}
        />
      </svg>
      <span className="diagram-caption">KEEL / THE FOUNDATION OF DELIVERY</span>
    </div>
  );
}
