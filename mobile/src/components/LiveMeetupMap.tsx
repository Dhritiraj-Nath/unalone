import React, { useCallback, useEffect, useMemo, useRef } from 'react';
import { Platform, StyleSheet, View } from 'react-native';
import * as Location from 'expo-location';
import { WebView, WebViewMessageEvent } from 'react-native-webview';
import { useApp } from '../context/AppContext';
import { useReducedMotion } from '../hooks/useReducedMotion';
import { useTheme } from '../hooks/useTheme';
import { Meetup } from '../types/unalone';

interface LiveMeetupMapProps {
  meetups: Meetup[];
  selectedMeetupId: string | null;
  onSelectMeetup: (id: string) => void;
}

interface MapPoint {
  id: string;
  title: string;
  area: string;
  activity: string;
  mode: string;
  count: number;
  capacity: number;
  lat: number;
  lng: number;
}

// Approximate public neighborhood centers in Bengaluru (never exact venue coordinates).
const AREA_COORDS: Array<{ match: string; lat: number; lng: number }> = [
  { match: 'indiranagar', lat: 12.9784, lng: 77.6408 },
  { match: 'koramangala', lat: 12.9352, lng: 77.6245 },
  { match: 'cubbon', lat: 12.9763, lng: 77.5929 },
  { match: 'jayanagar', lat: 12.9299, lng: 77.5824 },
  { match: 'hsr', lat: 12.9121, lng: 77.6446 },
  { match: 'whitefield', lat: 12.9698, lng: 77.7499 },
  { match: 'mg road', lat: 12.9756, lng: 77.6066 },
  { match: 'ulsoor', lat: 12.9817, lng: 77.6203 },
  { match: 'malleshwaram', lat: 13.0031, lng: 77.5643 },
];

// Approximate center representing the viewer's public neighborhood (NOT live personal GPS).
const USER_APPROX_AREA = {
  lat: 12.9716,
  lng: 77.5946,
  label: 'Your approximate area',
};

function approxCoordsFor(meetup: Meetup): { lat: number; lng: number } {
  const hay = meetup.approximate_area.toLowerCase();
  const matched = AREA_COORDS.find((a) => hay.includes(a.match));
  if (matched) {
    // Deterministic gentle offset (~120–250m) so pins in the same area don't stack dead-on.
    return {
      lat: matched.lat + (meetup.map_y - 0.5) * 0.008,
      lng: matched.lng + (meetup.map_x - 0.5) * 0.008,
    };
  }
  return {
    lat: 12.91 + meetup.map_y * 0.1,
    lng: 77.55 + meetup.map_x * 0.12,
  };
}

function buildLeafletHtml(params: {
  points: MapPoint[];
  selectedId: string | null;
  dark: boolean;
  accent: string;
  reducedMotion: boolean;
}): string {
  const payload = JSON.stringify(params).replace(/</g, '\\u003c');
  return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1,user-scalable=no" />
<link rel="stylesheet" href="https://unpkg.com/leaflet@1.9.4/dist/leaflet.css" crossorigin="" />
<style>
  html, body, #map { margin: 0; padding: 0; width: 100%; height: 100%; background: ${params.dark ? '#181E27' : '#EEF3F7'}; font-family: system-ui, -apple-system, sans-serif; overflow: hidden; }
  .leaflet-control-attribution { font-size: 9px !important; opacity: 0.72; }
  .leaflet-control-zoom { display: none; }

  .user-dot {
    width: 24px; height: 28px; position: relative;
    display: flex; flex-direction: column; align-items: center;
    transform: translate(-1px, -6px);
  }
  .user-head {
    width: 18px; height: 18px; border-radius: 50%;
    background: radial-gradient(circle at 32% 28%, #93C5FD, #2563EB 65%, #1D4ED8);
    border: 2.5px solid #FFFFFF;
    box-shadow: 0 3px 0 #1E40AF, 0 6px 12px rgba(37, 99, 235, 0.35);
    display: flex; align-items: center; justify-content: center;
    ${params.reducedMotion ? '' : 'animation: bob 2.2s ease-in-out infinite;'}
  }
  .user-head::before {
    content: ""; width: 6px; height: 6px; border-radius: 50%;
    background: #FFFFFF; opacity: 0.9;
  }
  .user-shadow {
    width: 14px; height: 5px; border-radius: 50%;
    background: rgba(15, 23, 42, 0.25);
    margin-top: 2px;
  }
  @keyframes bob {
    0%, 100% { transform: translateY(0); }
    50% { transform: translateY(-3px); }
  }

  .pin-wrap {
    display: flex; align-items: center; justify-content: center;
    transform: translate(-50%, -50%);
    cursor: pointer;
  }
  .pin {
    width: 44px; height: 44px; padding: 0;
    border-radius: 50%;
    background: #FFFFFF;
    color: #111111;
    border: 2.5px solid #111111;
    box-shadow: 3px 3px 0 #111111;
    display: flex; align-items: center; justify-content: center;
    transition: transform 0.14s ease, background 0.14s ease;
    position: relative;
  }
  .pin:hover {
    transform: translate(-1px, -2px) scale(1.06);
  }
  .pin.selected {
    background: #FFE97D;
    border-color: #111111;
    transform: translate(-1px, -2px) scale(1.16);
    box-shadow: 4px 4px 0 #111111;
  }
  .pin-mini {
    position: absolute; right: -4px; bottom: -4px;
    min-width: 18px; height: 18px; padding: 0 4px;
    border-radius: 999px;
    background: #2563EB; color: #FFFFFF;
    border: 1.5px solid #111111;
    font-size: 9.5px; font-weight: 900;
    display: flex; align-items: center; justify-content: center;
  }
  .pin.selected .pin-mini {
    background: #111111; color: #FFE97D;
  }

  .dist-pill {
    position: fixed; bottom: 12px; left: 50%; transform: translateX(-50%);
    z-index: 900;
    background: ${params.dark ? '#191919' : '#FFE97D'};
    color: ${params.dark ? '#F7F7F2' : '#111111'};
    border: 2.5px solid ${params.dark ? '#F7F7F2' : '#111111'};
    border-radius: 4px;
    padding: 6px 12px;
    font-size: 12px; font-weight: 800; letter-spacing: -0.01em;
    box-shadow: 3px 3px 0 ${params.dark ? '#F7F7F2' : '#111111'};
    display: flex; align-items: center; gap: 7px;
    white-space: nowrap;
    max-width: calc(100vw - 24px);
  }
  .dist-dot { width: 7px; height: 7px; border-radius: 2px; background: #2563EB; border: 1px solid #111111; flex-shrink: 0; }

  .map-ctrl {
    position: fixed; right: 12px; top: 12px; z-index: 900;
    display: flex; flex-direction: column;
    background: ${params.dark ? '#191919' : '#FFFFFF'};
    border: 2.5px solid ${params.dark ? '#F7F7F2' : '#111111'};
    border-radius: 4px;
    overflow: hidden;
    box-shadow: 3px 3px 0 ${params.dark ? '#F7F7F2' : '#111111'};
  }
  .ctrl-btn {
    width: 36px; height: 36px; border: none; border-bottom: 2px solid ${params.dark ? '#F7F7F2' : '#111111'};
    background: transparent;
    color: ${params.dark ? '#F7F7F2' : '#111111'};
    font-size: 16px; font-weight: 800; cursor: pointer;
    display: flex; align-items: center; justify-content: center;
  }
  .ctrl-btn:last-child { border-bottom: none; }
  .ctrl-btn:hover { background: #2563EB; color: #FFFFFF; }

  .privacy-pill {
    position: fixed; left: 12px; top: 12px; z-index: 900;
    background: ${params.dark ? '#191919' : '#FFFFFF'};
    color: ${params.dark ? '#F7F7F2' : '#111111'};
    border: 2px solid ${params.dark ? '#F7F7F2' : '#111111'};
    border-radius: 4px;
    padding: 4px 10px;
    font-size: 11px; font-weight: 800; text-transform: uppercase; letter-spacing: 0.03em;
    box-shadow: 2px 2px 0 ${params.dark ? '#F7F7F2' : '#111111'};
    display: flex; align-items: center; gap: 5px;
  }

  .style-bar {
    position: fixed; left: 12px; top: 44px; z-index: 900;
    display: flex; gap: 2px; padding: 3px;
    background: ${params.dark ? '#191919' : '#FFFFFF'};
    border: 2px solid ${params.dark ? '#F7F7F2' : '#111111'};
    border-radius: 4px;
    box-shadow: 3px 3px 0 ${params.dark ? '#F7F7F2' : '#111111'};
  }
  .style-btn {
    border: 1.5px solid transparent; background: transparent;
    color: ${params.dark ? '#F7F7F2' : '#111111'};
    font-size: 11px; font-weight: 800; text-transform: uppercase;
    padding: 4px 8px; border-radius: 2px; cursor: pointer;
  }
  .style-btn.active {
    background: #2563EB; color: #FFFFFF; border-color: #111111;
  }

  .live-chip {
    position: fixed; left: 12px; bottom: 12px; z-index: 900;
    border: 2.5px solid ${params.dark ? '#F7F7F2' : '#111111'};
    background: ${params.dark ? '#191919' : '#FFFFFF'};
    color: ${params.dark ? '#F7F7F2' : '#111111'};
    border-radius: 4px;
    padding: 6px 11px;
    font-size: 11px; font-weight: 900; text-transform: uppercase; cursor: pointer;
    box-shadow: 3px 3px 0 ${params.dark ? '#F7F7F2' : '#111111'};
    display: inline-flex; align-items: center; gap: 6px;
  }
  .live-chip.on {
    background: #2563EB; color: #FFFFFF;
  }
  .live-dot {
    width: 8px; height: 8px; border-radius: 50%; background: #94A3B8; border: 1.5px solid #111111;
  }
  .live-chip.on .live-dot {
    background: #86EFAC;
  }

  #map-stage {
    position: fixed; inset: 0;
    perspective: 1100px;
    overflow: hidden;
    background: ${params.dark ? '#0E131B' : '#EEF4FB'};
  }
  #map {
    position: absolute; inset: 0;
    transform-origin: 50% 65%;
    transition: transform 0.55s cubic-bezier(0.22, 1, 0.36, 1);
  }
  #map.tilt3d {
    transform: scale(1.16) rotateX(24deg) translateY(-4%);
  }
  /* Playful illustrated / Snap-Map / Zenly cartoon tint on real Esri street tiles */
  #map.cartoon .cartoon-tiles {
    filter: saturate(1.85) contrast(0.95) brightness(1.05) hue-rotate(-5deg);
  }
  #map.cartoon .pin {
    border: 2.5px solid #111111;
    box-shadow: 3px 3px 0 #111111;
  }
  #map.cartoon .pin.selected {
    background: #FFE97D;
    border: 3px solid #111111;
    box-shadow: 4px 4px 0 #111111;
  }

  @keyframes pulse {
    0% { transform: scale(0.55); opacity: 0.85; }
    100% { transform: scale(2.0); opacity: 0; }
  }
</style>
</head>
<body>
  <div id="map-stage"><div id="map" class="cartoon"></div></div>
  <div class="privacy-pill">
    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
    Approximate areas
  </div>
  <div class="style-bar" role="tablist" aria-label="Map style">
    <button class="style-btn active" data-style="cartoon" type="button">Cartoon</button>
    <button class="style-btn" data-style="street" type="button">Map</button>
    <button class="style-btn" data-style="hybrid" type="button">Hybrid</button>
    <button class="style-btn" data-style="sat" type="button">Satellite</button>
    <button class="style-btn" id="btn-3d" type="button">3D</button>
  </div>
  <div class="map-ctrl">
    <button class="ctrl-btn" id="btn-in" title="Zoom in" aria-label="Zoom in">
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M12 5v14M5 12h14"/></svg>
    </button>
    <button class="ctrl-btn" id="btn-out" title="Zoom out" aria-label="Zoom out">
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M5 12h14"/></svg>
    </button>
    <button class="ctrl-btn" id="btn-locate" title="Use my location" aria-label="Use my location">
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="4"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3"/></svg>
    </button>
    <button class="ctrl-btn" id="btn-fit" title="Show all areas" aria-label="Show all areas">
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"/></svg>
    </button>
  </div>
  <button class="live-chip" id="btn-live-toggle" type="button" title="Continuously detect my live location">
    <span class="live-dot"></span>
    <span id="live-label">Live GPS</span>
  </button>
  <div class="dist-pill" id="dist-pill"><span class="dist-dot"></span><span id="dist-text">Select a meetup area</span></div>

<script src="https://unpkg.com/leaflet@1.9.4/dist/leaflet.js" crossorigin=""></script>
<script>
(() => {
  const DATA = ${payload};
  const USER = { lat: ${USER_APPROX_AREA.lat}, lng: ${USER_APPROX_AREA.lng} };

  const map = L.map('map', {
    zoomControl: false,
    attributionControl: true
  }).setView([USER.lat, USER.lng], 12.6);

  const cartoonLayer = L.tileLayer(
    'https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer/tile/{z}/{y}/{x}',
    { maxZoom: 18, className: 'cartoon-tiles', attribution: 'Tiles &copy; Esri' }
  );
  const streetLayer = L.tileLayer(
    DATA.dark
      ? 'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Base/MapServer/tile/{z}/{y}/{x}'
      : 'https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer/tile/{z}/{y}/{x}',
    { maxZoom: 18, attribution: 'Tiles &copy; Esri' }
  );
  const satLayer = L.tileLayer(
    'https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}',
    { maxZoom: 18, attribution: 'Imagery &copy; Esri, Maxar' }
  );
  const roadsOverlay = L.tileLayer(
    'https://server.arcgisonline.com/ArcGIS/rest/services/Reference/World_Transportation/MapServer/tile/{z}/{y}/{x}',
    { maxZoom: 18, opacity: 0.9 }
  );
  const labelsOverlay = L.tileLayer(
    'https://server.arcgisonline.com/ArcGIS/rest/services/Reference/World_Boundaries_and_Places/MapServer/tile/{z}/{y}/{x}',
    { maxZoom: 18, opacity: 0.95 }
  );

  // Default to playful Cartoon / illustrated style on real street geometry
  const mapEl = document.getElementById('map');
  const activeStyleLayers = L.layerGroup([cartoonLayer]).addTo(map);

  function setMapStyle(style) {
    activeStyleLayers.clearLayers();
    mapEl.classList.toggle('cartoon', style === 'cartoon');
    if (style === 'cartoon') {
      activeStyleLayers.addLayer(cartoonLayer);
    } else if (style === 'street') {
      activeStyleLayers.addLayer(streetLayer);
    } else if (style === 'sat') {
      activeStyleLayers.addLayer(satLayer);
    } else {
      activeStyleLayers.addLayer(satLayer);
      activeStyleLayers.addLayer(roadsOverlay);
      activeStyleLayers.addLayer(labelsOverlay);
    }
    document.querySelectorAll('.style-btn[data-style]').forEach(btn => {
      btn.classList.toggle('active', btn.dataset.style === style);
    });
  }

  document.querySelectorAll('.style-btn[data-style]').forEach(btn => {
    btn.onclick = () => setMapStyle(btn.dataset.style);
  });

  const btn3d = document.getElementById('btn-3d');
  btn3d.onclick = () => {
    const on = mapEl.classList.toggle('tilt3d');
    btn3d.classList.toggle('active', on);
    setTimeout(() => map.invalidateSize(), 260);
  };

  // Viewer approximate area beacon (moves to real browser GPS only when user taps Locate me)
  const userCircle = L.circle([USER.lat, USER.lng], {
    radius: 360,
    color: '#0EA5E9',
    weight: 1.5,
    fillColor: '#0EA5E9',
    fillOpacity: 0.12
  }).addTo(map);

  const userMarker = L.marker([USER.lat, USER.lng], {
    icon: L.divIcon({
      className: '',
      html: '<div class="user-dot"><div class="user-head"></div><div class="user-shadow"></div></div>',
      iconSize: [24, 28],
      iconAnchor: [12, 22]
    }),
    interactive: false
  }).addTo(map);

  const markers = {};
  const circles = {};
  let routeGroup = L.layerGroup().addTo(map);
  let currentSelectedId = DATA.selectedId;

  function notifyHost(payload) {
    try {
      if (window.ReactNativeWebView && window.ReactNativeWebView.postMessage) {
        window.ReactNativeWebView.postMessage(JSON.stringify(payload));
      } else if (window.parent && window.parent.postMessage) {
        window.parent.postMessage(payload, '*');
      }
    } catch (_) {}
  }

  function haversineKm(a, b) {
    const R = 6371;
    const dLat = (b.lat - a.lat) * Math.PI / 180;
    const dLng = (b.lng - a.lng) * Math.PI / 180;
    const s = Math.sin(dLat/2)**2 + Math.cos(a.lat*Math.PI/180)*Math.cos(b.lat*Math.PI/180)*Math.sin(dLng/2)**2;
    return R * 2 * Math.atan2(Math.sqrt(s), Math.sqrt(1 - s));
  }

  function bearingDeg(a, b) {
    const y = Math.sin((b.lng - a.lng) * Math.PI / 180) * Math.cos(b.lat * Math.PI / 180);
    const x = Math.cos(a.lat * Math.PI / 180) * Math.sin(b.lat * Math.PI / 180) -
              Math.sin(a.lat * Math.PI / 180) * Math.cos(b.lat * Math.PI / 180) * Math.cos((b.lng - a.lng) * Math.PI / 180);
    return (Math.atan2(y, x) * 180 / Math.PI + 360) % 360;
  }

  function createCurvePoints(a, b, steps = 28) {
    const midLat = (a.lat + b.lat) / 2;
    const midLng = (a.lng + b.lng) / 2;
    const dLat = b.lat - a.lat;
    const dLng = b.lng - a.lng;
    // Slight arc offset perpendicular to segment for clean Google-Maps-like look
    const ctrlLat = midLat - dLng * 0.16;
    const ctrlLng = midLng + dLat * 0.16;
    const pts = [];
    for (let i = 0; i <= steps; i++) {
      const t = i / steps;
      const u = 1 - t;
      pts.push([
        u*u*a.lat + 2*u*t*ctrlLat + t*t*b.lat,
        u*u*a.lng + 2*u*t*ctrlLng + t*t*b.lng
      ]);
    }
    return pts;
  }

  // Cute Neo-Brutalist illustrated boy / girl / duo character SVGs (deterministic per meetup)
  function characterSvg(index) {
    const chars = [
      // Girl with bob hair & warm smile
      '<svg width="32" height="32" viewBox="0 0 36 36" fill="none">' +
        '<path d="M8 19C8 11 12 7 18 7C24 7 28 11 28 19V25H8V19Z" fill="#1E293B" stroke="#111111" stroke-width="1.8"/>' +
        '<circle cx="18" cy="18" r="8.2" fill="#FDE2C8" stroke="#111111" stroke-width="1.8"/>' +
        '<path d="M11 14C13 10.5 23 10.5 25 14" fill="#1E293B" stroke="#111111" stroke-width="1.5"/>' +
        '<circle cx="15" cy="18" r="1.3" fill="#111111"/><circle cx="21" cy="18" r="1.3" fill="#111111"/>' +
        '<path d="M15 21.5Q18 24 21 21.5" stroke="#111111" stroke-width="1.7" stroke-linecap="round"/>' +
        '<path d="M11 32C11 27.5 14 26 18 26C22 26 25 27.5 25 32" fill="#2563EB" stroke="#111111" stroke-width="1.8"/></svg>',
      // Boy with short cap/hair & blue hoodie
      '<svg width="32" height="32" viewBox="0 0 36 36" fill="none">' +
        '<circle cx="18" cy="18" r="8.4" fill="#F6C8A5" stroke="#111111" stroke-width="1.8"/>' +
        '<path d="M9.8 15.5C10.5 9.8 14 7.5 18.5 7.5C23 7.5 26 10 26.2 15.2C23.5 13 14 13 9.8 15.5Z" fill="#0F172A" stroke="#111111" stroke-width="1.6"/>' +
        '<circle cx="15" cy="18.2" r="1.3" fill="#111111"/><circle cx="21" cy="18.2" r="1.3" fill="#111111"/>' +
        '<path d="M15.2 21.8Q18 24 20.8 21.8" stroke="#111111" stroke-width="1.7" stroke-linecap="round"/>' +
        '<path d="M11 32C11 27.5 14 26 18 26C22 26 25 27.5 25 32" fill="#86EFAC" stroke="#111111" stroke-width="1.8"/></svg>',
      // Girl with ponytail & glasses
      '<svg width="32" height="32" viewBox="0 0 36 36" fill="none">' +
        '<circle cx="27" cy="13" r="4" fill="#7C2D12" stroke="#111111" stroke-width="1.6"/>' +
        '<circle cx="18" cy="18" r="8.4" fill="#E8B896" stroke="#111111" stroke-width="1.8"/>' +
        '<path d="M9.8 15.5C10.5 9.5 14.5 7.5 18 7.5C22.5 7.5 26 10 26.2 15.5Z" fill="#7C2D12" stroke="#111111" stroke-width="1.6"/>' +
        '<circle cx="14.5" cy="18.2" r="2.7" stroke="#111111" stroke-width="1.4" fill="#FFFFFF" fill-opacity="0.4"/>' +
        '<circle cx="21.5" cy="18.2" r="2.7" stroke="#111111" stroke-width="1.4" fill="#FFFFFF" fill-opacity="0.4"/>' +
        '<circle cx="14.5" cy="18.2" r="1" fill="#111111"/><circle cx="21.5" cy="18.2" r="1" fill="#111111"/>' +
        '<path d="M15.5 22.3Q18 24.2 20.5 22.3" stroke="#111111" stroke-width="1.5" stroke-linecap="round"/>' +
        '<path d="M11 32C11 27.5 14 26 18 26C22 26 25 27.5 25 32" fill="#FFE97D" stroke="#111111" stroke-width="1.8"/></svg>',
      // Boy with curly hair & bright beanie
      '<svg width="32" height="32" viewBox="0 0 36 36" fill="none">' +
        '<circle cx="18" cy="18.5" r="8.3" fill="#D49A6A" stroke="#111111" stroke-width="1.8"/>' +
        '<path d="M9.6 15C10 8.5 26 8.5 26.4 15Z" fill="#2563EB" stroke="#111111" stroke-width="1.8"/>' +
        '<rect x="9" y="13.5" width="18" height="3.2" rx="1.6" fill="#FFE97D" stroke="#111111" stroke-width="1.5"/>' +
        '<circle cx="15" cy="19" r="1.3" fill="#111111"/><circle cx="21" cy="19" r="1.3" fill="#111111"/>' +
        '<path d="M15.2 22.3Q18 24.6 20.8 22.3" stroke="#111111" stroke-width="1.7" stroke-linecap="round"/>' +
        '<path d="M11 32C11 27.5 14 26 18 26C22 26 25 27.5 25 32" fill="#93C5FD" stroke="#111111" stroke-width="1.8"/></svg>'
    ];
    return chars[index % chars.length];
  }

  function renderMarkers(selId) {
    DATA.points.forEach((p, idx) => {
      const isSel = p.id === selId;
      const html = '<div class="pin-wrap"><div class="pin ' + (isSel ? 'selected' : '') + '">' +
        characterSvg(idx) +
        '<span class="pin-mini">' + p.count + '</span></div></div>';

      if (markers[p.id]) {
        markers[p.id].setIcon(L.divIcon({ className: '', html, iconSize: [44, 44], iconAnchor: [0, 0] }));
        markers[p.id].setZIndexOffset(isSel ? 500 : 100);
        circles[p.id].setStyle({
          fillOpacity: isSel ? 0.22 : 0.16,
          weight: isSel ? 2 : 1.2
        });
      } else {
        circles[p.id] = L.circle([p.lat, p.lng], {
          radius: 460,
          color: '#111111',
          weight: isSel ? 2 : 1.2,
          dashArray: isSel ? '' : '4 4',
          fillColor: isSel ? '#2563EB' : '#FFE97D',
          fillOpacity: isSel ? 0.22 : 0.16
        }).addTo(map);

        const m = L.marker([p.lat, p.lng], {
          icon: L.divIcon({ className: '', html, iconSize: [44, 44], iconAnchor: [0, 0] }),
          zIndexOffset: isSel ? 500 : 100
        }).addTo(map);
        m.on('click', () => {
          selectPoint(p.id, true);
          notifyHost({ type: 'unalone:selectMeetup', id: p.id });
        });
        markers[p.id] = m;
      }
    });
  }

  function selectPoint(selId, autoZoom) {
    currentSelectedId = selId;
    renderMarkers(selId);
    routeGroup.clearLayers();
    const target = DATA.points.find(p => p.id === selId);
    if (!target) return;

    const curve = createCurvePoints(USER, target, 36);

    // Bold Neo-Brutalist route line: crisp ink casing + electric blue inner stroke
    L.polyline(curve, { color: '#111111', weight: 6.5, opacity: 0.95, lineCap: 'round', lineJoin: 'round' }).addTo(routeGroup);
    L.polyline(curve, {
      color: '#2563EB',
      weight: 3.5,
      opacity: 1,
      lineCap: 'round',
      lineJoin: 'round'
    }).addTo(routeGroup);

    const km = haversineKm(USER, target);
    const shortArea = target.area.split('·')[0].trim();
    const mins = Math.max(4, Math.round(km * 3.2)); // realistic city ride estimate
    document.getElementById('dist-text').textContent =
      shortArea + '  ·  ' + km.toFixed(1) + ' km  ·  ~' + mins + ' min';

    if (autoZoom) {
      const bounds = L.latLngBounds([[USER.lat, USER.lng], [target.lat, target.lng]]);
      map.flyToBounds(bounds.pad(0.32), { duration: DATA.reducedMotion ? 0 : 0.6, maxZoom: 15 });
    }
  }

  function fitAll() {
    const coords = [[USER.lat, USER.lng], ...DATA.points.map(p => [p.lat, p.lng])];
    map.flyToBounds(L.latLngBounds(coords).pad(0.22), { duration: DATA.reducedMotion ? 0 : 0.6 });
  }

  renderMarkers(DATA.selectedId);
  if (DATA.selectedId) {
    selectPoint(DATA.selectedId, true);
  } else {
    fitAll();
  }

  document.getElementById('btn-in').onclick = () => map.zoomIn();
  document.getElementById('btn-out').onclick = () => map.zoomOut();
  document.getElementById('btn-fit').onclick = fitAll;
  let liveActive = false;
  const liveBtn = document.getElementById('btn-live-toggle');
  const liveLabel = document.getElementById('live-label');
  const distText = document.getElementById('dist-text');

  function applyUserPosition(lat, lng, shouldFly) {
    USER.lat = lat;
    USER.lng = lng;
    userCircle.setLatLng([lat, lng]);
    userMarker.setLatLng([lat, lng]);
    if (shouldFly) {
      map.flyTo([lat, lng], 14.5, { duration: DATA.reducedMotion ? 0 : 0.65 });
    }
    if (currentSelectedId) selectPoint(currentSelectedId, false);
  }

  // Ask the native/host React Native layer (expo-location) for real GPS so
  // iOS/Android Expo Go & Chrome never fail due to WebView/iframe sandbox rules.
  liveBtn.onclick = () => {
    if (liveActive) {
      liveActive = false;
      liveBtn.classList.remove('on');
      liveLabel.textContent = 'Live GPS';
      notifyHost({ type: 'unalone:stopLiveGps' });
      if (!currentSelectedId) distText.textContent = 'Live GPS paused';
      return;
    }
    liveLabel.textContent = 'Locating…';
    distText.textContent = 'Requesting location permission…';
    notifyHost({ type: 'unalone:startLiveGps' });
  };

  document.getElementById('btn-locate').onclick = () => {
    distText.textContent = 'Finding your location…';
    notifyHost({ type: 'unalone:locateOnce' });
  };

  window.unaloneLocation = payload => {
    if (!payload) return;
    if (payload.error) {
      liveActive = false;
      liveBtn.classList.remove('on');
      liveLabel.textContent = 'Live GPS';
      distText.textContent = payload.error;
      return;
    }
    if (payload.live) {
      liveActive = true;
      liveBtn.classList.add('on');
      liveLabel.textContent = 'Live ON';
    }
    applyUserPosition(payload.lat, payload.lng, Boolean(payload.fly));
    if (!currentSelectedId && payload.fly) {
      distText.textContent = payload.live ? 'Live GPS active' : 'Centered on your location';
    }
  };

  window.unaloneFocus = id => selectPoint(id, true);
  window.addEventListener('message', e => {
    if (!e.data) return;
    if (e.data.type === 'unalone:focusMeetup') {
      selectPoint(e.data.id, true);
    } else if (e.data.type === 'unalone:userLocation') {
      window.unaloneLocation(e.data);
    }
  });
})();
</script>
</body>
</html>`;
}

export function LiveMeetupMap({
  meetups,
  selectedMeetupId,
  onSelectMeetup,
}: LiveMeetupMapProps) {
  const { preview } = useApp();
  const theme = useTheme(preview.themeOverride);
  const reducedMotion = useReducedMotion();
  const iframeRef = useRef<HTMLIFrameElement | null>(null);
  const webViewRef = useRef<WebView | null>(null);
  const locationSubRef = useRef<Location.LocationSubscription | null>(null);

  const sendLocationToMap = useCallback(
    (payload: { lat?: number; lng?: number; live?: boolean; fly?: boolean; error?: string }) => {
      if (Platform.OS === 'web') {
        iframeRef.current?.contentWindow?.postMessage(
          { type: 'unalone:userLocation', ...payload },
          '*'
        );
      } else {
        webViewRef.current?.injectJavaScript(
          `window.unaloneLocation && window.unaloneLocation(${JSON.stringify(payload)}); true;`
        );
      }
    },
    []
  );

  const stopLiveWatch = useCallback(() => {
    locationSubRef.current?.remove();
    locationSubRef.current = null;
  }, []);

  const locateOnce = useCallback(async () => {
    try {
      const { status } = await Location.requestForegroundPermissionsAsync();
      if (status !== 'granted') {
        sendLocationToMap({ error: 'Allow location permission in Expo Go / Settings' });
        return;
      }
      const pos = await Location.getCurrentPositionAsync({
        accuracy: Location.Accuracy.Balanced,
      });
      sendLocationToMap({
        lat: pos.coords.latitude,
        lng: pos.coords.longitude,
        live: false,
        fly: true,
      });
    } catch {
      sendLocationToMap({ error: 'Could not read GPS — turn on Location Services' });
    }
  }, [sendLocationToMap]);

  const startLiveWatch = useCallback(async () => {
    try {
      const { status } = await Location.requestForegroundPermissionsAsync();
      if (status !== 'granted') {
        sendLocationToMap({ error: 'Allow location permission in Expo Go / Settings' });
        return;
      }
      stopLiveWatch();
      let firstFix = true;
      const sub = await Location.watchPositionAsync(
        {
          accuracy: Location.Accuracy.Balanced,
          timeInterval: 3000,
          distanceInterval: 10,
        },
        (pos) => {
          sendLocationToMap({
            lat: pos.coords.latitude,
            lng: pos.coords.longitude,
            live: true,
            fly: firstFix,
          });
          firstFix = false;
        }
      );
      locationSubRef.current = sub;
    } catch {
      sendLocationToMap({ error: 'Could not start GPS — turn on Location Services' });
    }
  }, [sendLocationToMap, stopLiveWatch]);

  useEffect(() => {
    return () => stopLiveWatch();
  }, [stopLiveWatch]);

  const handleMapEvent = useCallback(
    (data: { type?: string; id?: string }) => {
      if (!data?.type) return;
      if (data.type === 'unalone:selectMeetup' && typeof data.id === 'string') {
        onSelectMeetup(data.id);
      } else if (data.type === 'unalone:startLiveGps') {
        void startLiveWatch();
      } else if (data.type === 'unalone:stopLiveGps') {
        stopLiveWatch();
      } else if (data.type === 'unalone:locateOnce') {
        void locateOnce();
      }
    },
    [onSelectMeetup, startLiveWatch, stopLiveWatch, locateOnce]
  );

  const points: MapPoint[] = useMemo(
    () =>
      meetups.map((m) => {
        const coords = approxCoordsFor(m);
        return {
          id: m.id,
          title: m.title,
          area: m.approximate_area,
          activity: m.activity_category,
          mode: m.mode,
          count: m.participant_count,
          capacity: m.max_capacity,
          lat: coords.lat,
          lng: coords.lng,
        };
      }),
    [meetups]
  );

  // Listen for events emitted by the Leaflet iframe on web.
  useEffect(() => {
    if (Platform.OS !== 'web') return;
    const handleMessage = (event: MessageEvent) => {
      handleMapEvent(event.data);
    };
    window.addEventListener('message', handleMessage);
    return () => window.removeEventListener('message', handleMessage);
  }, [handleMapEvent]);

  // Smoothly auto-zoom and draw route line when selection changes.
  useEffect(() => {
    if (!selectedMeetupId) return;
    if (Platform.OS === 'web') {
      iframeRef.current?.contentWindow?.postMessage(
        { type: 'unalone:focusMeetup', id: selectedMeetupId },
        '*'
      );
    } else {
      webViewRef.current?.injectJavaScript(
        `window.unaloneFocus && window.unaloneFocus(${JSON.stringify(selectedMeetupId)}); true;`
      );
    }
  }, [selectedMeetupId]);

  const handleNativeMessage = (event: WebViewMessageEvent) => {
    try {
      handleMapEvent(JSON.parse(event.nativeEvent.data));
    } catch {
      // Ignore malformed bridge messages.
    }
  };

  const initialHtml = useMemo(
    () =>
      buildLeafletHtml({
        points,
        selectedId: selectedMeetupId,
        dark: theme.isDark,
        accent: theme.colors.accent,
        reducedMotion,
      }),
    // Rebuild map document only when meetup list, theme, or reduced motion changes.
    // Selection changes animate smoothly via message/injectJavaScript without reloading tiles.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [points, theme.isDark, theme.colors.accent, reducedMotion]
  );

  const frameStyle = [
    styles.frameWrap,
    {
      borderColor: theme.colors.border,
      borderRadius: theme.radii.card,
      backgroundColor: theme.colors.mapBg,
    },
    theme.cardShadow,
  ];

  if (Platform.OS === 'web') {
    return (
      <View
        style={frameStyle}
        accessibilityLabel="Interactive live map showing approximate public meetup areas. Switch to List view for a full text alternative."
      >
        {React.createElement('iframe', {
          ref: iframeRef,
          title: 'Unalone Live Meetup Map',
          srcDoc: initialHtml,
          allow: 'geolocation',
          style: {
            border: 'none',
            width: '100%',
            height: '100%',
            display: 'block',
            borderRadius: 2,
          },
        })}
      </View>
    );
  }

  const NativeWebView = WebView as unknown as React.ComponentType<{
    ref?: React.Ref<unknown>;
    source: { html: string; baseUrl?: string };
    originWhitelist: string[];
    javaScriptEnabled: boolean;
    domStorageEnabled: boolean;
    geolocationEnabled: boolean;
    onMessage: (event: WebViewMessageEvent) => void;
    style: object;
  }>;

  return (
    <View
      style={frameStyle}
      accessibilityLabel="Interactive live map showing approximate public meetup areas. Switch to List view for a full text alternative."
    >
      <NativeWebView
        ref={webViewRef}
        source={{ html: initialHtml, baseUrl: 'https://server.arcgisonline.com' }}
        originWhitelist={['*']}
        javaScriptEnabled
        domStorageEnabled
        geolocationEnabled
        onMessage={handleNativeMessage}
        style={styles.webview}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  frameWrap: {
    height: 360,
    width: '100%',
    overflow: 'hidden',
    borderWidth: 2.5,
  },
  webview: {
    flex: 1,
    backgroundColor: 'transparent',
  },
});
