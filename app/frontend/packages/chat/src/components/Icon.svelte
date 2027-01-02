<script lang="ts" module>
  import ArrowDownToLine from 'lucide-svelte/icons/arrow-down-to-line'
  import ArrowUp from 'lucide-svelte/icons/arrow-up'
  import ArrowDown from 'lucide-svelte/icons/arrow-down'
  import ArrowRight from 'lucide-svelte/icons/arrow-right'
  import BarChart from 'lucide-svelte/icons/chart-no-axes-column'
  import Bookmark from 'lucide-svelte/icons/bookmark'
  import BookmarkCheck from 'lucide-svelte/icons/bookmark-check'
  import Briefcase from 'lucide-svelte/icons/briefcase'
  import Check from 'lucide-svelte/icons/check'
  import ChevronDown from 'lucide-svelte/icons/chevron-down'
  import ChevronLeft from 'lucide-svelte/icons/chevron-left'
  import ChevronRight from 'lucide-svelte/icons/chevron-right'
  import CircleArrowUp from 'lucide-svelte/icons/circle-arrow-up'
  import SlidersHorizontal from 'lucide-svelte/icons/sliders-horizontal'
  import GitBranch from 'lucide-svelte/icons/git-branch'
  import GitBranchPlus from 'lucide-svelte/icons/git-branch-plus'
  import RadioTower from 'lucide-svelte/icons/radio-tower'
  import ChevronUp from 'lucide-svelte/icons/chevron-up'
  import ChevronsLeft from 'lucide-svelte/icons/chevrons-left'
  import ChevronsRight from 'lucide-svelte/icons/chevrons-right'
  import ChevronsDownUp from 'lucide-svelte/icons/chevrons-down-up'
  import ChevronsUpDown from 'lucide-svelte/icons/chevrons-up-down'
  import CircleAlert from 'lucide-svelte/icons/circle-alert'
  import Code from 'lucide-svelte/icons/code'
  import Coffee from 'lucide-svelte/icons/coffee'
  import Copy from 'lucide-svelte/icons/copy'
  import ClipboardPaste from 'lucide-svelte/icons/clipboard-paste'
  import Scissors from 'lucide-svelte/icons/scissors'
  import Download from 'lucide-svelte/icons/download'
  import File from 'lucide-svelte/icons/file'
  import FileText from 'lucide-svelte/icons/file-text'
  import Clapperboard from 'lucide-svelte/icons/clapperboard'
  import Flag from 'lucide-svelte/icons/flag'
  import FlaskConical from 'lucide-svelte/icons/flask-conical'
  import FastForward from 'lucide-svelte/icons/fast-forward'
  import FolderOpen from 'lucide-svelte/icons/folder-open'
  import Ellipsis from 'lucide-svelte/icons/ellipsis'
  import Eye from 'lucide-svelte/icons/eye'
  import GlobeLock from 'lucide-svelte/icons/globe-lock'
  import Hand from 'lucide-svelte/icons/hand'
  import ZoomIn from 'lucide-svelte/icons/zoom-in'
  import ZoomOut from 'lucide-svelte/icons/zoom-out'
  import Zap from 'lucide-svelte/icons/zap'
  import Gauge from 'lucide-svelte/icons/gauge'
  import Film from 'lucide-svelte/icons/film'
  import ImageIcon from 'lucide-svelte/icons/image'
  import Info from 'lucide-svelte/icons/info'
  import Lightbulb from 'lucide-svelte/icons/lightbulb'
  import ListCollapse from 'lucide-svelte/icons/list-collapse'
  import ListTree from 'lucide-svelte/icons/list-tree'
  import ListOrdered from 'lucide-svelte/icons/list-ordered'
  import Loader from 'lucide-svelte/icons/loader-circle'
  import LogIn from 'lucide-svelte/icons/log-in'
  import MessageCircle from 'lucide-svelte/icons/message-circle'
  import Music from 'lucide-svelte/icons/music'
  import MessageSquareText from 'lucide-svelte/icons/message-square-text'
  import Microscope from 'lucide-svelte/icons/microscope'
  import Monitor from 'lucide-svelte/icons/monitor'
  import Server from 'lucide-svelte/icons/server'
  import QrCode from 'lucide-svelte/icons/qr-code'
  import ArrowLeft from 'lucide-svelte/icons/arrow-left'
  import Folder from 'lucide-svelte/icons/folder'
  import FolderPlus from 'lucide-svelte/icons/folder-plus'
  import LayoutTemplate from 'lucide-svelte/icons/layout-template'
  import Paperclip from 'lucide-svelte/icons/paperclip'
  import WifiOff from 'lucide-svelte/icons/wifi-off'
  import Smartphone from 'lucide-svelte/icons/smartphone'
  import Moon from 'lucide-svelte/icons/moon'
  import PanelRightClose from 'lucide-svelte/icons/panel-right-close'
  import PanelRightOpen from 'lucide-svelte/icons/panel-right-open'
  import Pencil from 'lucide-svelte/icons/pencil'
  import Play from 'lucide-svelte/icons/play'
  import Maximize from 'lucide-svelte/icons/maximize'
  import Minimize from 'lucide-svelte/icons/minimize'
  import Presentation from 'lucide-svelte/icons/presentation'
  import Plus from 'lucide-svelte/icons/plus'
  import Clock from 'lucide-svelte/icons/clock'
  import CirclePause from 'lucide-svelte/icons/circle-pause'
  import ListPlus from 'lucide-svelte/icons/list-plus'
  import Rewind from 'lucide-svelte/icons/rewind'
  import ScanSearch from 'lucide-svelte/icons/scan-search'
  import Search from 'lucide-svelte/icons/search'
  import KeyRound from 'lucide-svelte/icons/key-round'
  import ListChecks from 'lucide-svelte/icons/list-checks'
  import MessageCircleQuestion from 'lucide-svelte/icons/message-circle-question-mark'
  import Plug from 'lucide-svelte/icons/plug'
  import RotateCcw from 'lucide-svelte/icons/rotate-ccw'
  import Shield from 'lucide-svelte/icons/shield'
  import Unplug from 'lucide-svelte/icons/unplug'
  import LockKeyhole from 'lucide-svelte/icons/lock-keyhole'
  import LockKeyholeOpen from 'lucide-svelte/icons/lock-keyhole-open'
  import Settings from 'lucide-svelte/icons/settings'
  import ShieldCheck from 'lucide-svelte/icons/shield-check'
  import ShieldX from 'lucide-svelte/icons/shield-x'
  import Shrink from 'lucide-svelte/icons/shrink'
  import Sparkles from 'lucide-svelte/icons/sparkles'
  import Square from 'lucide-svelte/icons/square'
  import Sun from 'lucide-svelte/icons/sun'
  import Table from 'lucide-svelte/icons/table'
  import Trash from 'lucide-svelte/icons/trash-2'
  import TriangleAlert from 'lucide-svelte/icons/triangle-alert'
  import Users from 'lucide-svelte/icons/users'
  import Wrench from 'lucide-svelte/icons/wrench'
  import X from 'lucide-svelte/icons/x'
  import Pin from 'lucide-svelte/icons/pin'
  import PinOff from 'lucide-svelte/icons/pin-off'
  import Archive from 'lucide-svelte/icons/archive'
  import ArchiveRestore from 'lucide-svelte/icons/archive-restore'
  import Bell from 'lucide-svelte/icons/bell'
  import FilePen from 'lucide-svelte/icons/file-pen'
  import FilePlus from 'lucide-svelte/icons/file-plus'
  import Terminal from 'lucide-svelte/icons/terminal'
  import ExternalLink from 'lucide-svelte/icons/external-link'
  import FolderSearch from 'lucide-svelte/icons/folder-search'
  import Layers from 'lucide-svelte/icons/layers'
  import FileX from 'lucide-svelte/icons/file-x'
  import FileCode from 'lucide-svelte/icons/file-code'
  import History from 'lucide-svelte/icons/history'
  import Star from 'lucide-svelte/icons/star'
  import Scale from 'lucide-svelte/icons/scale'
  import TableOfContents from 'lucide-svelte/icons/table-of-contents'
  import PencilLine from 'lucide-svelte/icons/pencil-line'
  import Share2 from 'lucide-svelte/icons/share-2'
  import ThumbsUp from 'lucide-svelte/icons/thumbs-up'
  import ThumbsDown from 'lucide-svelte/icons/thumbs-down'

  // Icon names as used in YAML config (Lucide's kebab-case), plus a few
  // the app uses itself. Unknown names fall back to a neutral glyph.
  const ICONS = {
    'arrow-up': ArrowUp, 'arrow-down': ArrowDown, 'arrow-right': ArrowRight, 'arrow-down-to-line': ArrowDownToLine, 'bar-chart': BarChart, bookmark: Bookmark, 'bookmark-check': BookmarkCheck,
    briefcase: Briefcase, check: Check, 'chevron-down': ChevronDown, 'chevron-up': ChevronUp, 'chevron-left': ChevronLeft, 'chevron-right': ChevronRight,
    'chevrons-down-up': ChevronsDownUp, 'chevrons-up-down': ChevronsUpDown, 'list-collapse': ListCollapse, 'list-tree': ListTree,
    'chevrons-left': ChevronsLeft, 'chevrons-right': ChevronsRight, 'circle-alert': CircleAlert, code: Code, coffee: Coffee,
    copy: Copy, 'clipboard-paste': ClipboardPaste, scissors: Scissors, download: Download, file: File, 'file-text': FileText, clapperboard: Clapperboard, music: Music, film: Film, image: ImageIcon, 'folder-open': FolderOpen, gauge: Gauge, loader: Loader, 'log-in': LogIn,
    'message-circle': MessageCircle, microscope: Microscope, monitor: Monitor, server: Server, 'qr-code': QrCode, smartphone: Smartphone, 'arrow-left': ArrowLeft, folder: Folder, paperclip: Paperclip, 'wifi-off': WifiOff, moon: Moon, 'panel-right-close': PanelRightClose, 'panel-right-open': PanelRightOpen, pencil: Pencil,
    plus: Plus, clock: Clock, 'circle-pause': CirclePause, 'list-plus': ListPlus, play: Play, maximize: Maximize, minimize: Minimize, presentation: Presentation, rewind: Rewind, search: Search, plug: Plug, unplug: Unplug, 'lock-keyhole': LockKeyhole, 'lock-keyhole-open': LockKeyholeOpen, 'key-round': KeyRound, 'list-checks': ListChecks, 'pencil-line': PencilLine, 'message-circle-question': MessageCircleQuestion, 'rotate-ccw': RotateCcw, shield: Shield, 'fast-forward': FastForward, settings: Settings, 'shield-check': ShieldCheck, 'shield-x': ShieldX, shrink: Shrink, sparkles: Sparkles, square: Square,
    sun: Sun, table: Table, trash: Trash, ellipsis: Ellipsis, flag: Flag, 'flask-conical': FlaskConical, info: Info,
    lightbulb: Lightbulb, 'list-ordered': ListOrdered, 'message-square-text': MessageSquareText, 'scan-search': ScanSearch, 'triangle-alert': TriangleAlert, users: Users, wrench: Wrench, x: X,
    eye: Eye, 'globe-lock': GlobeLock, hand: Hand, zap: Zap, 'zoom-in': ZoomIn, 'zoom-out': ZoomOut,
    bell: Bell, 'file-pen': FilePen, 'git-branch': GitBranch, 'git-branch-plus': GitBranchPlus,'radio-tower': RadioTower, 'circle-arrow-up': CircleArrowUp, 'sliders-horizontal': SlidersHorizontal, 'file-plus': FilePlus, terminal: Terminal, 'external-link': ExternalLink, 'folder-search': FolderSearch, layers: Layers, 'file-x': FileX, 'file-code': FileCode, history: History, star: Star, scale: Scale, 'table-of-contents': TableOfContents,
    pin: Pin, 'pin-off': PinOff, archive: Archive, 'archive-restore': ArchiveRestore,
    'folder-plus': FolderPlus, 'layout-template': LayoutTemplate, 'share-2': Share2, 'thumbs-up': ThumbsUp, 'thumbs-down': ThumbsDown,
  } as const

  export type IconName = keyof typeof ICONS
</script>

<script lang="ts">
  interface Props {
    name: string
    size?: number
    label?: string
    spin?: boolean
    fill?: boolean // solid shapes (triangles, a set bookmark) instead of outlines
    flip?: boolean // mirrored left to right (a left-pointing play triangle)
  }

  let { name, size = 16, label, spin = false, fill = false, flip = false }: Props = $props()
  const Cmp = $derived(ICONS[name as IconName] ?? Sparkles)
</script>

<span class="icon" class:spin class:flip role={label ? 'img' : undefined} aria-label={label} aria-hidden={label ? undefined : 'true'}>
  <Cmp {size} strokeWidth={fill ? 1.5 : 1.75} fill={fill ? 'currentColor' : 'none'} />
</span>

<style>
  .icon {
    display: inline-flex;
    flex: none;
    line-height: 0;
  }
  .flip {
    transform: scaleX(-1);
  }
  /* The drawing turns, about its own centre: the wrapper may be stretched
     by its row, or the drawing nudged within it (top: 2px to sit on a
     line), and turning the wrapper then made the circle wander. */
  .spin :global(svg) {
    transform-origin: 50% 50%;
    animation: spin 0.9s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
