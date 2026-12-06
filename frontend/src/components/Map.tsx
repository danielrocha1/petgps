import { useEffect } from "react";
import { MapContainer, TileLayer, CircleMarker, Circle, Popup, useMap, useMapEvents } from "react-leaflet";
import "leaflet/dist/leaflet.css";
import type { LatLngBoundsExpression } from "leaflet";

// Provedor de mapas configurável (VITE_MAP_TILE_URL). Padrão: OpenStreetMap — para tráfego alto use um provedor contratado.
const TILE_URL = import.meta.env.VITE_MAP_TILE_URL || "https://tile.openstreetmap.org/{z}/{x}/{y}.png";
const ATTRIBUTION = import.meta.env.VITE_MAP_ATTRIBUTION || '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>';
const BRAZIL: [number, number] = [-14.235, -51.925];

export type MapPoint = { id: string; lat: number; lng: number; accuracy?: number | null; color?: string; label?: React.ReactNode; weight?: number };

function Fit({ points, focus }: { points: MapPoint[]; focus?: string | null }) {
  const map = useMap();
  useEffect(() => {
    const f = focus ? points.find((p) => p.id === focus) : null;
    if (f) map.setView([f.lat, f.lng], 16);
    else if (points.length === 1) map.setView([points[0].lat, points[0].lng], 15);
    else if (points.length > 1) map.fitBounds(points.map((p) => [p.lat, p.lng]) as LatLngBoundsExpression, { padding: [30, 30] });
  }, [map, points, focus]);
  return null;
}

export function MapView({ points, height = 420, focus }: { points: MapPoint[]; height?: number; focus?: string | null }) {
  return (
    <div style={{ height }} className="overflow-hidden rounded-xl border border-line">
      <MapContainer center={BRAZIL} zoom={4} style={{ height: "100%", width: "100%" }} scrollWheelZoom>
        <TileLayer url={TILE_URL} attribution={ATTRIBUTION} />
        {points.map((p) => (
          <span key={p.id}>
            {p.accuracy ? <Circle center={[p.lat, p.lng]} radius={p.accuracy} pathOptions={{ color: p.color ?? "var(--chart-2)", weight: 1, fillOpacity: 0.08 }} /> : null}
            <CircleMarker center={[p.lat, p.lng]} radius={p.weight ?? 8} pathOptions={{ color: "var(--surface)", weight: 2, fillColor: p.color ?? "var(--chart-2)", fillOpacity: 1 }}>
              {p.label && <Popup>{p.label}</Popup>}
            </CircleMarker>
          </span>
        ))}
        <Fit points={points} focus={focus} />
      </MapContainer>
    </div>
  );
}

function Picker({ onPick }: { onPick: (lat: number, lng: number) => void }) {
  useMapEvents({ click: (e) => onPick(e.latlng.lat, e.latlng.lng) });
  return null;
}

// MapPicker permite marcar manualmente um ponto aproximado.
export function MapPicker({ value, onPick, height = 300 }: { value: { lat: number; lng: number } | null; onPick: (lat: number, lng: number) => void; height?: number }) {
  return (
    <div style={{ height }} className="overflow-hidden rounded-xl border border-line">
      <MapContainer center={value ? [value.lat, value.lng] : BRAZIL} zoom={value ? 15 : 4} style={{ height: "100%", width: "100%" }}>
        <TileLayer url={TILE_URL} attribution={ATTRIBUTION} />
        <Picker onPick={onPick} />
        {value && <CircleMarker center={[value.lat, value.lng]} radius={10} pathOptions={{ color: "var(--surface)", weight: 3, fillColor: "var(--info)", fillOpacity: 1 }} />}
      </MapContainer>
    </div>
  );
}
