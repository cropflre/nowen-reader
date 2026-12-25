import '../audiobook_casting.dart';

// ============================================================
// 端侧语音包目录。模型权重只在用户点击下载后存放到
// <应用支持目录>/voice_packs/<id>/，绝不进入 Git 或 APK assets。
// URL / SHA256 / 体积来自 sherpa-onnx 官方发布页的 checksum.txt（2026-12 核对）。
// 男声标注的「低音 / 中音 / 高音」按官方示例音频测得的基频中位数划分：
// <110Hz 低音，110–125 中低音，125–140 中音，140–160 中高音，≥160 高音。
// ============================================================

enum VoicePackModelType { kokoro, vits, matcha }

// pack.json 可能来自手动导入或被截断：类型不对的字段取默认值，不抛错。
int _jsonInt(Object? value) => switch (value) {
      final num number => number.toInt(),
      final String text => int.tryParse(text.trim()) ?? 0,
      _ => 0,
    };

List<Object?> _jsonList(Object? value) => value is List ? value : const [];

/// 语音包需要下载的一个文件（压缩包或单个模型文件）。
class VoicePackDownload {
  const VoicePackDownload({
    required this.url,
    required this.sha256,
    required this.sizeBytes,
    this.fileName,
  });

  final String url;

  /// 小写十六进制；下载后在后台 Isolate 中逐块校验。
  final String sha256;
  final int sizeBytes;

  /// 单文件下载时保存为该名字（例如 vocoder）。
  final String? fileName;

  bool get isArchive => url.endsWith('.tar.bz2') || url.endsWith('.zip');

  String get archiveName => Uri.parse(url).pathSegments.last;

  factory VoicePackDownload.fromJson(Map<String, dynamic> json) =>
      VoicePackDownload(
        url: '${json['url'] ?? ''}',
        sha256: '${json['sha256'] ?? ''}'.toLowerCase(),
        sizeBytes: _jsonInt(json['sizeBytes']),
        fileName: switch (json['fileName']) {
          final String name when name.isNotEmpty => name,
          _ => null,
        },
      );

  Map<String, dynamic> toJson() => {
        'url': url,
        'sha256': sha256,
        'sizeBytes': sizeBytes,
        if (fileName != null) 'fileName': fileName,
      };
}

/// 模型文件布局（相对于解包后的根目录）。缺省值按 sherpa-onnx 的发布包约定自动探测。
class VoicePackFiles {
  const VoicePackFiles({
    this.model = '',
    this.voices = '',
    this.tokens = 'tokens.txt',
    this.lexicon = const [],
    this.ruleFsts = const [],
    this.vocoder = '',
  });

  final String model;
  final String voices;
  final String tokens;
  final List<String> lexicon;
  final List<String> ruleFsts;
  final String vocoder;

  factory VoicePackFiles.fromJson(Map<String, dynamic> json) {
    List<String> list(Object? value) =>
        value is List ? [for (final item in value) '$item'] : const [];
    return VoicePackFiles(
      model: '${json['model'] ?? ''}',
      voices: '${json['voices'] ?? ''}',
      tokens: '${json['tokens'] ?? 'tokens.txt'}',
      lexicon: list(json['lexicon']),
      ruleFsts: list(json['ruleFsts']),
      vocoder: '${json['vocoder'] ?? ''}',
    );
  }

  Map<String, dynamic> toJson() => {
        'model': model,
        'voices': voices,
        'tokens': tokens,
        'lexicon': lexicon,
        'ruleFsts': ruleFsts,
        'vocoder': vocoder,
      };
}

class VoicePackSpec {
  const VoicePackSpec({
    required this.id,
    required this.name,
    required this.description,
    required this.type,
    required this.downloads,
    required this.rootDir,
    required this.files,
    required this.languages,
    required this.sampleRate,
    required this.speakers,
    this.speakerNames = const {},
    this.maleVoices = 0,
    this.femaleVoices = 0,
  });

  final String id;
  final String name;
  final String description;
  final VoicePackModelType type;
  final List<VoicePackDownload> downloads;

  /// 压缩包解开后的顶层目录名。
  final String rootDir;
  final VoicePackFiles files;
  final List<String> languages;
  final int sampleRate;
  final OnDeviceSpeakerMap speakers;

  /// 试听列表中展示的说话人名称（编号 → 名称）。
  final Map<int, String> speakerNames;

  /// 包内可用的中文男声 / 女声数量（单一音色的包为 1 / 0 或 0 / 1），
  /// 用于列表标签与按性别筛选；导入的自定义包未知，均为 0。
  final int maleVoices;
  final int femaleVoices;

  int get totalBytes =>
      downloads.fold(0, (sum, download) => sum + download.sizeBytes);

  bool get isMultiSpeaker =>
      speakers.male.isNotEmpty || speakers.female.isNotEmpty;

  /// 列表卡片上的标签：多角色、男声 / 女声数量、语种。
  List<String> get tags => localizedTags(isEnglish: false);

  String _effectiveLang(bool isEnglish, String? langCode) {
    if (langCode != null && langCode.isNotEmpty) return langCode;
    return isEnglish ? 'en' : 'zh-CN';
  }

  List<String> localizedTags({bool isEnglish = false, String? langCode}) {
    final lang = _effectiveLang(isEnglish, langCode);
    switch (lang) {
      case 'en':
        return [
          if (isMultiSpeaker) 'Multi-role',
          if (maleVoices == 1)
            'Male'
          else if (maleVoices > 1)
            '$maleVoices Male',
          if (femaleVoices == 1)
            'Female'
          else if (femaleVoices > 1)
            '$femaleVoices Female',
          if (languages.contains('en')) 'ZH/EN',
        ];
      case 'ja':
        return [
          if (isMultiSpeaker) 'マルチロール',
          if (maleVoices == 1)
            '男性'
          else if (maleVoices > 1)
            '男性 $maleVoices 名',
          if (femaleVoices == 1)
            '女性'
          else if (femaleVoices > 1)
            '女性 $femaleVoices 名',
          if (languages.contains('en')) '中英',
        ];
      case 'zh-TW':
        return [
          if (isMultiSpeaker) '多角色',
          if (maleVoices == 1)
            '男聲'
          else if (maleVoices > 1)
            '男聲 $maleVoices 個',
          if (femaleVoices == 1)
            '女聲'
          else if (femaleVoices > 1)
            '女聲 $femaleVoices 個',
          if (languages.contains('en')) '中英',
        ];
      default:
        return [
          if (isMultiSpeaker) '多角色',
          if (maleVoices == 1)
            '男声'
          else if (maleVoices > 1)
            '男声 $maleVoices 个',
          if (femaleVoices == 1)
            '女声'
          else if (femaleVoices > 1)
            '女声 $femaleVoices 个',
          if (languages.contains('en')) '中英',
        ];
    }
  }

  /// 面向界面的多语言名称（内置语音包提供多语言名称，自定义导入包保留原名）。
  String localizedName({bool isEnglish = false, String? langCode}) {
    final lang = _effectiveLang(isEnglish, langCode);
    switch (lang) {
      case 'en':
        return _enVoicePackNames[id] ?? name;
      case 'ja':
        return _jaVoicePackNames[id] ?? _enVoicePackNames[id] ?? name;
      case 'zh-TW':
        return _zhTwVoicePackNames[id] ?? name;
      default:
        return name;
    }
  }

  /// 面向界面的多语言简介。
  String localizedDescription({bool isEnglish = false, String? langCode}) {
    final lang = _effectiveLang(isEnglish, langCode);
    switch (lang) {
      case 'en':
        return _enVoicePackDescriptions[id] ?? description;
      case 'ja':
        return _jaVoicePackDescriptions[id] ??
            _enVoicePackDescriptions[id] ??
            description;
      case 'zh-TW':
        return _zhTwVoicePackDescriptions[id] ?? description;
      default:
        return description;
    }
  }

  /// 面向界面的多语言说话人名称。
  String localizedSpeakerName(int id, {bool isEnglish = false, String? langCode}) {
    final raw = speakerNames[id] ?? '$id';
    final lang = _effectiveLang(isEnglish, langCode);
    switch (lang) {
      case 'en':
        return raw
            .replaceFirst('女声 ', 'Female ')
            .replaceFirst('男声 ', 'Male ')
            .replaceFirst('童声 ', 'Child ')
            .replaceAll('（旁白）', ' (Narrator)')
            .replaceAll(' · 中低音', ' · Low-mid')
            .replaceAll(' · 中高音', ' · Mid-high')
            .replaceAll(' · 中音', ' · Medium')
            .replaceAll(' · 低音', ' · Low')
            .replaceAll(' · 高音', ' · High');
      case 'ja':
        return raw
            .replaceFirst('女声 ', '女性 ')
            .replaceFirst('男声 ', '男性 ')
            .replaceFirst('童声 ', '子ども ')
            .replaceAll('（旁白）', '（ナレーター）')
            .replaceAll(' · 中低音', ' · 中低音')
            .replaceAll(' · 中高音', ' · 中高音')
            .replaceAll(' · 中音', ' · 中音')
            .replaceAll(' · 低音', ' · 低音')
            .replaceAll(' · 高音', ' · 高音');
      case 'zh-TW':
        return raw
            .replaceFirst('女声 ', '女聲 ')
            .replaceFirst('男声 ', '男聲 ')
            .replaceFirst('童声 ', '童聲 ');
      default:
        return raw;
    }
  }

  /// 说话人的性别：在男 / 女角色池中，或名称以「男声」/「女声」开头；未知为空串。
  String speakerGender(int id) {
    if (speakers.male.contains(id)) return 'male';
    if (speakers.female.contains(id)) return 'female';
    final name = speakerNames[id] ?? '';
    if (name.startsWith('男声')) return 'male';
    if (name.startsWith('女声')) return 'female';
    return '';
  }

  factory VoicePackSpec.fromJson(Map<String, dynamic> json) {
    Map<String, dynamic> map(Object? value) => value is Map
        ? value.map((key, value) => MapEntry('$key', value))
        : <String, dynamic>{};
    final names = <int, String>{};
    for (final entry in map(json['speakerNames']).entries) {
      final id = int.tryParse(entry.key);
      if (id != null) names[id] = '${entry.value}';
    }
    return VoicePackSpec(
      id: '${json['id'] ?? ''}',
      name: '${json['name'] ?? ''}',
      description: '${json['description'] ?? ''}',
      type: VoicePackModelType.values
              .where((type) => type.name == json['type'])
              .firstOrNull ??
          VoicePackModelType.vits,
      downloads: [
        for (final item in _jsonList(json['downloads']))
          if (item is Map) VoicePackDownload.fromJson(map(item)),
      ],
      rootDir: '${json['rootDir'] ?? ''}',
      files: VoicePackFiles.fromJson(map(json['files'])),
      languages: [for (final item in _jsonList(json['languages'])) '$item'],
      sampleRate: _jsonInt(json['sampleRate']),
      speakers: OnDeviceSpeakerMap.fromJson(map(json['speakers'])),
      speakerNames: names,
      maleVoices: _jsonInt(json['maleVoices']),
      femaleVoices: _jsonInt(json['femaleVoices']),
    );
  }

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'description': description,
        'type': type.name,
        'downloads': [for (final item in downloads) item.toJson()],
        'rootDir': rootDir,
        'files': files.toJson(),
        'languages': languages,
        'sampleRate': sampleRate,
        'speakers': speakers.toJson(),
        'speakerNames': {
          for (final entry in speakerNames.entries) '${entry.key}': entry.value
        },
        'maleVoices': maleVoices,
        'femaleVoices': femaleVoices,
      };
}

const _release =
    'https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models';

/// 内置目录，按「多角色 → 单一男声 → 单一女声」排列。
/// Kokoro v1.1：3~57 为中文女声，58~102 为中文男声。
const builtinVoicePacks = <VoicePackSpec>[
  VoicePackSpec(
    id: 'kokoro-int8-multi-lang-v1_1',
    name: 'Kokoro 多语种 v1.1（int8）',
    description: '中英双语，103 个音色（中文男声 45 个、女声 55 个），'
        '支持男女角色区分，音质最好；约 140 MB',
    type: VoicePackModelType.kokoro,
    downloads: [
      VoicePackDownload(
        url: '$_release/kokoro-int8-multi-lang-v1_1.tar.bz2',
        sha256:
            '259c9c8bc906d6078e4e0570421885dabb68b539c2f970fcbb890a58eeaf3e9c',
        sizeBytes: 147052523,
      ),
    ],
    rootDir: 'kokoro-int8-multi-lang-v1_1',
    files: VoicePackFiles(
      voices: 'voices.bin',
      lexicon: ['lexicon-us-en.txt', 'lexicon-zh.txt'],
      ruleFsts: ['phone-zh.fst', 'date-zh.fst', 'number-zh.fst'],
    ),
    languages: ['zh', 'en'],
    sampleRate: 24000,
    speakers: OnDeviceSpeakerMap(
      narrator: [3],
      // 男角色按出场顺序轮转：中音、高音、低音交替，前几位男角色音高差异最大；
      // zm_020 音高最高（约 205Hz），放在最后留给少年角色。
      male: [59, 87, 63, 91, 81, 95, 78, 71, 67, 85, 102, 66],
      female: [4, 5, 6, 7, 8, 9],
      thought: [3],
      system: [58],
    ),
    speakerNames: {
      3: '女声 zf_001（旁白）',
      4: '女声 zf_002',
      5: '女声 zf_003',
      6: '女声 zf_004',
      7: '女声 zf_005',
      8: '女声 zf_006',
      9: '女声 zf_007',
      58: '男声 zm_009 · 中低音',
      59: '男声 zm_010 · 中音',
      60: '男声 zm_011 · 中低音',
      61: '男声 zm_012 · 中音',
      62: '男声 zm_013 · 中低音',
      63: '男声 zm_014 · 低音',
      64: '男声 zm_015 · 中低音',
      65: '男声 zm_016 · 中高音',
      66: '男声 zm_020 · 高音',
      67: '男声 zm_025 · 中低音',
      68: '男声 zm_029 · 低音',
      69: '男声 zm_030 · 中低音',
      70: '男声 zm_031 · 中低音',
      71: '男声 zm_033 · 低音',
      72: '男声 zm_034 · 低音',
      73: '男声 zm_035 · 中音',
      74: '男声 zm_037 · 低音',
      75: '男声 zm_041 · 高音',
      76: '男声 zm_045 · 中高音',
      77: '男声 zm_050 · 中高音',
      78: '男声 zm_052 · 中高音',
      79: '男声 zm_053 · 中音',
      80: '男声 zm_054 · 中高音',
      81: '男声 zm_055 · 中低音',
      82: '男声 zm_056 · 中高音',
      83: '男声 zm_057 · 中音',
      84: '男声 zm_058 · 中低音',
      85: '男声 zm_061 · 高音',
      86: '男声 zm_062 · 中高音',
      87: '男声 zm_063 · 高音',
      88: '男声 zm_064 · 低音',
      89: '男声 zm_065 · 高音',
      90: '男声 zm_066 · 中音',
      91: '男声 zm_068 · 中高音',
      92: '男声 zm_069 · 中高音',
      93: '男声 zm_080 · 中低音',
      94: '男声 zm_081 · 中音',
      95: '男声 zm_082 · 中音',
      96: '男声 zm_089 · 中高音',
      97: '男声 zm_091 · 中高音',
      98: '男声 zm_095 · 高音',
      99: '男声 zm_096 · 中高音',
      100: '男声 zm_097 · 中低音',
      101: '男声 zm_098 · 低音',
      102: '男声 zm_100 · 中音',
    },
    maleVoices: 45,
    femaleVoices: 55,
  ),
  VoicePackSpec(
    id: 'kokoro-int8-multi-lang-v1_0',
    name: 'Kokoro 多语种 v1.0（int8）',
    description: '中英双语；中文男声 yunjian、yunyang（中低音）、yunxi（高音）'
        '与童声 yunxia，另有 4 个女声，支持男女角色区分；约 126 MB',
    type: VoicePackModelType.kokoro,
    downloads: [
      VoicePackDownload(
        url: '$_release/kokoro-int8-multi-lang-v1_0.tar.bz2',
        sha256:
            '72c347230107ef8a31098ec4d468a605244beef5f1ed00db97efa13518800653',
        sizeBytes: 132353410,
      ),
    ],
    rootDir: 'kokoro-int8-multi-lang-v1_0',
    files: VoicePackFiles(
      voices: 'voices.bin',
      lexicon: ['lexicon-us-en.txt', 'lexicon-zh.txt'],
      ruleFsts: ['phone-zh.fst', 'date-zh.fst', 'number-zh.fst'],
    ),
    languages: ['zh', 'en'],
    sampleRate: 24000,
    // 45~52 为中文音色；童声 yunxia 不进成年男角色池。
    speakers: OnDeviceSpeakerMap(
      narrator: [47],
      male: [50, 49, 52],
      female: [48, 46, 45],
      thought: [47],
      system: [52],
    ),
    speakerNames: {
      45: '女声 zf_xiaobei',
      46: '女声 zf_xiaoni',
      47: '女声 zf_xiaoxiao（旁白）',
      48: '女声 zf_xiaoyi',
      49: '男声 zm_yunjian · 中低音',
      50: '男声 zm_yunxi · 高音',
      51: '童声 zm_yunxia',
      52: '男声 zm_yunyang · 中低音',
    },
    maleVoices: 3,
    femaleVoices: 4,
  ),
  VoicePackSpec(
    id: 'vits-piper-zh_CN-chaowen-medium-int8',
    name: 'Piper 中文男声·超文（int8）',
    description: '单一男声（中高音，偏年轻），体积最小、速度快；约 13 MB',
    type: VoicePackModelType.vits,
    downloads: [
      VoicePackDownload(
        url: '$_release/vits-piper-zh_CN-chaowen-medium-int8.tar.bz2',
        sha256:
            'f5f7c8628427fbb259ea4b7ec1a9a822a0c04e3f267071f0abfa0610371d9e0c',
        sizeBytes: 14011298,
      ),
    ],
    rootDir: 'vits-piper-zh_CN-chaowen-medium-int8',
    files: VoicePackFiles(
      model: 'zh_CN-chaowen-medium.onnx',
      lexicon: ['lexicon.txt'],
      ruleFsts: ['phone.fst', 'date.fst', 'number.fst'],
    ),
    languages: ['zh'],
    sampleRate: 22050,
    speakers: OnDeviceSpeakerMap(narrator: [0]),
    maleVoices: 1,
  ),
  VoicePackSpec(
    id: 'vits-zh-hf-fanchen-wnj',
    name: 'VITS 中文男声（wnj）',
    description: '单一男声（中低音），16 kHz；约 114 MB',
    type: VoicePackModelType.vits,
    downloads: [
      VoicePackDownload(
        url: '$_release/vits-zh-hf-fanchen-wnj.tar.bz2',
        sha256:
            '4035c68899e951ccc6e863e6088ba0898fba0ccd5a88df7f2b784a9b0da88503',
        sizeBytes: 119159130,
      ),
    ],
    rootDir: 'vits-zh-hf-fanchen-wnj',
    files: VoicePackFiles(
      model: 'vits-zh-hf-fanchen-wnj.onnx',
      lexicon: ['lexicon.txt'],
      ruleFsts: ['phone.fst', 'date.fst', 'number.fst'],
    ),
    languages: ['zh'],
    sampleRate: 16000,
    speakers: OnDeviceSpeakerMap(narrator: [0]),
    maleVoices: 1,
  ),
  VoicePackSpec(
    id: 'matcha-icefall-zh-baker',
    name: 'Matcha 中文女声（标贝）',
    description: '单一女声，体积小、速度快；需同时下载 HiFiGAN 声码器；约 76 MB',
    type: VoicePackModelType.matcha,
    downloads: [
      VoicePackDownload(
        url: '$_release/matcha-icefall-zh-baker.tar.bz2',
        sha256:
            'ae70096b19c6e283ea351a26b8a718ce6427c8bde8c1da22eb46a5478d39a69b',
        sizeBytes: 75455267,
      ),
      VoicePackDownload(
        url:
            'https://github.com/k2-fsa/sherpa-onnx/releases/download/vocoder-models/hifigan_v2.onnx',
        sha256:
            'a41d404cce7924493540238da5b30a4bc14b6ddaf1a37f3c79fa4f59548c19f0',
        sizeBytes: 3749714,
        fileName: 'hifigan_v2.onnx',
      ),
    ],
    rootDir: 'matcha-icefall-zh-baker',
    files: VoicePackFiles(
      model: 'model-steps-3.onnx',
      lexicon: ['lexicon.txt'],
      ruleFsts: ['phone.fst', 'date.fst', 'number.fst'],
      vocoder: 'hifigan_v2.onnx',
    ),
    languages: ['zh'],
    sampleRate: 22050,
    speakers: OnDeviceSpeakerMap(narrator: [0]),
    femaleVoices: 1,
  ),
  VoicePackSpec(
    id: 'vits-melo-tts-zh_en',
    name: 'MeloTTS 中英混读',
    description: '单一女声，中英混读自然；约 167 MB',
    type: VoicePackModelType.vits,
    downloads: [
      VoicePackDownload(
        url: '$_release/vits-melo-tts-zh_en.tar.bz2',
        sha256:
            'e58351ed7149f290a54534538badd4077cdbe6fddc964b24d0bee870415d1514',
        sizeBytes: 167006755,
      ),
    ],
    rootDir: 'vits-melo-tts-zh_en',
    files: VoicePackFiles(
      lexicon: ['lexicon.txt'],
      ruleFsts: ['date.fst', 'phone.fst', 'number.fst', 'new_heteronym.fst'],
    ),
    languages: ['zh', 'en'],
    sampleRate: 44100,
    speakers: OnDeviceSpeakerMap(narrator: [0]),
    femaleVoices: 1,
  ),
];

const _zhTwVoicePackNames = <String, String>{
  'kokoro-int8-multi-lang-v1_1': 'Kokoro 多語種 v1.1 (int8)',
  'kokoro-int8-multi-lang-v1_0': 'Kokoro 多語種 v1.0 (int8)',
  'vits-piper-zh_CN-chaowen-medium-int8': 'Piper 中文男聲 · 超文 (int8)',
  'vits-zh-hf-fanchen-wnj': 'VITS 中文男聲 (wnj)',
  'matcha-icefall-zh-baker': 'Matcha 中文女聲 (Baker)',
  'vits-melo-tts-zh_en': 'MeloTTS 中英混讀',
};

const _zhTwVoicePackDescriptions = <String, String>{
  'kokoro-int8-multi-lang-v1_1':
      '中英雙語，103 種音色（45 個中文男聲、55 個女聲），支援多角色配音，品質最佳；約 140 MB',
  'kokoro-int8-multi-lang-v1_0':
      '中英雙語；男聲包含雲健、雲揚（中低音）、雲希（高音）、童聲雲夏與 4 個女聲；約 126 MB',
  'vits-piper-zh_CN-chaowen-medium-int8':
      '單一男聲（中高音，年輕感），體積最小、速度最快；約 13 MB',
  'vits-zh-hf-fanchen-wnj': '單一男聲（中低音），16 kHz；約 114 MB',
  'matcha-icefall-zh-baker': '單一女聲，體積小巧、合成快速；內含 HiFiGAN 聲碼器；約 76 MB',
  'vits-melo-tts-zh_en': '單一女聲，中英混讀自然流暢；約 167 MB',
};

const _jaVoicePackNames = <String, String>{
  'kokoro-int8-multi-lang-v1_1': 'Kokoro 多言語 v1.1 (int8)',
  'kokoro-int8-multi-lang-v1_0': 'Kokoro 多言語 v1.0 (int8)',
  'vits-piper-zh_CN-chaowen-medium-int8': 'Piper 中国語男性 · Chaowen (int8)',
  'vits-zh-hf-fanchen-wnj': 'VITS 中国語男性 (wnj)',
  'matcha-icefall-zh-baker': 'Matcha 中国語女性 (Baker)',
  'vits-melo-tts-zh_en': 'MeloTTS 中英バイリンガル',
};

const _jaVoicePackDescriptions = <String, String>{
  'kokoro-int8-multi-lang-v1_1':
      '中英対応、103 音声（中国語男性 45・女性 55）、マルチロール対応・最高品質；約 140 MB',
  'kokoro-int8-multi-lang-v1_0':
      '中英対応；男性（低〜高音）・子ども・女性 4 音声を収録；約 126 MB',
  'vits-piper-zh_CN-chaowen-medium-int8': '単一男性音声（中高音）、最小・最速；約 13 MB',
  'vits-zh-hf-fanchen-wnj': '単一男性音声（中低音）、16 kHz；約 114 MB',
  'matcha-icefall-zh-baker': '単一女性音声、軽量・高速；HiFiGAN ボコーダー同梱；約 76 MB',
  'vits-melo-tts-zh_en': '単一女性音声、自然な中英混在読み上げ；約 167 MB',
};

const _enVoicePackNames = <String, String>{
  'kokoro-int8-multi-lang-v1_1': 'Kokoro Multilingual v1.1 (int8)',
  'kokoro-int8-multi-lang-v1_0': 'Kokoro Multilingual v1.0 (int8)',
  'vits-piper-zh_CN-chaowen-medium-int8': 'Piper Chinese Male · Chaowen (int8)',
  'vits-zh-hf-fanchen-wnj': 'VITS Chinese Male (wnj)',
  'matcha-icefall-zh-baker': 'Matcha Chinese Female (Baker)',
  'vits-melo-tts-zh_en': 'MeloTTS Chinese & English',
};

const _enVoicePackDescriptions = <String, String>{
  'kokoro-int8-multi-lang-v1_1':
      'Chinese & English, 103 voices (45 Chinese male, 55 female), supports multi-role casting, best quality; ~140 MB',
  'kokoro-int8-multi-lang-v1_0':
      'Chinese & English; male voices yunjian, yunyang (low-mid), yunxi (high), child yunxia, plus 4 female voices; ~126 MB',
  'vits-piper-zh_CN-chaowen-medium-int8':
      'Single male voice (mid-high, youthful), smallest & fastest; ~13 MB',
  'vits-zh-hf-fanchen-wnj': 'Single male voice (low-mid), 16 kHz; ~114 MB',
  'matcha-icefall-zh-baker':
      'Single female voice, compact & fast; includes HiFiGAN vocoder; ~76 MB',
  'vits-melo-tts-zh_en':
      'Single female voice, natural Chinese-English bilingual reading; ~167 MB',
};

VoicePackSpec? builtinVoicePack(String id) =>
    builtinVoicePacks.where((pack) => pack.id == id).firstOrNull;

/// 手动导入时按压缩包文件名匹配内置目录（匹配上才能用 SHA256 校验）。
VoicePackSpec? builtinVoicePackForArchive(String fileName) {
  final name = fileName.split(RegExp(r'[\\/]')).last;
  return builtinVoicePacks
      .where((pack) =>
          pack.downloads.any((download) => download.archiveName == name))
      .firstOrNull;
}
