import type { SVGProps } from "react";

/** Small stroke icon set (24x24, currentColor). Decorative: hidden from assistive technology. */
function Icon({ paths, ...p }: SVGProps<SVGSVGElement> & { paths: string[] }) {
  return (
    <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false" {...p}>
      {paths.map((x, i) => (
        <path key={i} d={x} />
      ))}
    </svg>
  );
}
const mk = (paths: string[]) => (p: SVGProps<SVGSVGElement>) => <Icon paths={paths} {...p} />;

export const IconHome = mk(["M3 11l9-8 9 8", "M5 10v10h5v-6h4v6h5V10"]);
export const IconGrid = mk(["M4 4h6v6H4z", "M14 4h6v6h-6z", "M4 14h6v6H4z", "M14 14h6v6h-6z"]);
export const IconBook = mk(["M4 5a2 2 0 012-2h13v16H6a2 2 0 00-2 2z", "M4 19V5", "M9 7h6"]);
export const IconCalendar = mk(["M4 6h16v14H4z", "M4 10h16", "M8 3v4", "M16 3v4"]);
export const IconClock = mk(["M12 21a9 9 0 100-18 9 9 0 000 18z", "M12 7v5l3 2"]);
export const IconList = mk(["M8 6h12", "M8 12h12", "M8 18h12", "M4 6h.01", "M4 12h.01", "M4 18h.01"]);
export const IconCheck = mk(["M5 12l5 5L20 7"]);
export const IconSparkle = mk(["M12 3l1.8 4.7L18.5 9.5 13.8 11.3 12 16l-1.8-4.7L5.5 9.5l4.7-1.8z", "M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z"]);
export const IconUsers = mk(["M16 20v-1a4 4 0 00-4-4H7a4 4 0 00-4 4v1", "M9.5 11a3.5 3.5 0 100-7 3.5 3.5 0 000 7z", "M21 20v-1a4 4 0 00-3-3.9", "M16 4.1a3.5 3.5 0 010 6.8"]);
export const IconTarget = mk(["M12 21a9 9 0 100-18 9 9 0 000 18z", "M12 16a4 4 0 100-8 4 4 0 000 8z", "M12 12h.01"]);
export const IconLock = mk(["M6 11h12v9H6z", "M8 11V8a4 4 0 118 0v3"]);
export const IconMenu = mk(["M4 6h16", "M4 12h16", "M4 18h16"]);
export const IconClose = mk(["M6 6l12 12", "M18 6L6 18"]);
export const IconPlus = mk(["M12 5v14", "M5 12h14"]);
export const IconMoon = mk(["M20 14.5A8.5 8.5 0 019.5 4 8.5 8.5 0 1020 14.5z"]);
export const IconSun = mk(["M12 16a4 4 0 100-8 4 4 0 000 8z", "M12 2v2", "M12 20v2", "M4.9 4.9l1.4 1.4", "M17.7 17.7l1.4 1.4", "M2 12h2", "M20 12h2", "M4.9 19.1l1.4-1.4", "M17.7 6.3l1.4-1.4"]);
export const IconChevron = mk(["M6 9l6 6 6-6"]);
export const IconArrow = mk(["M5 12h14", "M13 6l6 6-6 6"]);
export const IconLogout = mk(["M9 4H5v16h4", "M16 8l4 4-4 4", "M20 12H9"]);
export const IconCube = mk(["M12 3l8 4.5v9L12 21l-8-4.5v-9z", "M12 12l8-4.5", "M12 12v9", "M12 12L4 7.5"]);
export const IconCode = mk(["M8 8l-5 4 5 4", "M16 8l5 4-5 4", "M14 5l-4 14"]);
export const IconChart = mk(["M4 20V10", "M10 20V4", "M16 20v-7", "M22 20H2"]);

export const IconBriefcase = mk(["M3 8h18v12H3z", "M9 8V5h6v3", "M3 13h18"]);

export const IconGraph = mk(["M6 6h.01", "M18 6h.01", "M12 18h.01", "M6 6l6 12", "M18 6l-6 12", "M6 6h12"]);
