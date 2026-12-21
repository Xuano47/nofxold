export function HeaderWaves() {
  return (
    <svg
      aria-hidden="true"
      className="pointer-events-none absolute inset-0 h-full w-full"
      viewBox="0 0 1600 200"
      preserveAspectRatio="xMidYMid slice"
      fill="none"
    >
      <g stroke="#D5D8DE" strokeWidth="2.5" strokeLinecap="round">
        <path
          d="M0 132 C 120 34 212 8 322 78 C 432 148 504 188 624 120 C 744 52 824 2 952 60 C 1080 118 1152 168 1280 110 C 1392 60 1500 30 1600 90"
          opacity="0.55"
        />
        <path
          d="M0 62 C 160 122 252 170 392 130 C 532 90 612 12 760 52 C 900 90 962 188 1112 150 C 1252 116 1380 42 1600 82"
          opacity="0.4"
        />
        <path
          d="M0 172 C 180 132 322 190 472 160 C 642 126 702 62 852 92 C 1002 122 1082 180 1232 150 C 1382 120 1482 92 1600 132"
          opacity="0.32"
        />
      </g>
      <g stroke="#D5D8DE" strokeWidth="2" opacity="0.4">
        <circle cx="1090" cy="96" r="34" />
        <circle cx="1090" cy="96" r="58" />
        <circle cx="1090" cy="96" r="88" />
      </g>
      <circle cx="1090" cy="96" r="4" fill="#D5D8DE" opacity="0.55" />
    </svg>
  )
}
