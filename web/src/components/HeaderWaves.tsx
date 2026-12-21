export function HeaderWaves() {
  return (
    <svg
      aria-hidden="true"
      className="pointer-events-none absolute inset-0 h-full w-full"
      viewBox="0 0 1200 180"
      fill="none"
      preserveAspectRatio="xMidYMid slice"
      xmlns="http://www.w3.org/2000/svg"
    >
      {/* 同心圆 + 中心圆点 */}
      <circle cx="600" cy="90" r="140" stroke="#D3DCE1" strokeOpacity="0.32" strokeWidth="1.5" />
      <circle cx="600" cy="90" r="82" stroke="#D3DCE1" strokeOpacity="0.4" strokeWidth="1.5" />
      <circle cx="600" cy="90" r="6" fill="#CBD5DC" fillOpacity="0.45" />

      {/* 主粗波浪线（大弧度） */}
      <path
        d="M-40 165 C 120 165, 220 20, 380 20 C 540 20, 620 155, 790 155 C 960 155, 1040 45, 1240 45"
        stroke="#CBD5DC"
        strokeOpacity="0.38"
        strokeWidth="8"
        strokeLinecap="round"
      />

      {/* 次细波浪线（错位交织） */}
      <path
        d="M-40 105 C 160 105, 260 165, 430 165 C 600 165, 700 28, 880 28 C 1060 28, 1120 115, 1240 115"
        stroke="#DDE4E8"
        strokeOpacity="0.55"
        strokeWidth="4"
        strokeLinecap="round"
      />
    </svg>
  )
}
