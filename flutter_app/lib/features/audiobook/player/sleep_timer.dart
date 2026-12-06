import 'dart:async';

enum AudioBookSleepMode { off, timed, endOfChapter }

/// 定时关闭：15/30/60 分钟或本章结束。倒计时显示由界面自行刷新，
/// 这里只在到点或模式变化时回调，避免每秒重建整个阅读页。
class AudioBookSleepTimer {
  AudioBookSleepTimer({required this.onExpired, this.onChanged});

  final void Function() onExpired;
  final void Function()? onChanged;

  AudioBookSleepMode _mode = AudioBookSleepMode.off;
  DateTime? _deadline;
  Timer? _timer;

  AudioBookSleepMode get mode => _mode;
  DateTime? get deadline => _deadline;

  Duration? get remaining {
    final deadline = _deadline;
    if (deadline == null) return null;
    final left = deadline.difference(DateTime.now());
    return left.isNegative ? Duration.zero : left;
  }

  void start(Duration duration) {
    _timer?.cancel();
    _mode = AudioBookSleepMode.timed;
    _deadline = DateTime.now().add(duration);
    _timer = Timer(duration, _expire);
    onChanged?.call();
  }

  void untilChapterEnd() {
    _timer?.cancel();
    _timer = null;
    _deadline = null;
    _mode = AudioBookSleepMode.endOfChapter;
    onChanged?.call();
  }

  void cancel() {
    if (_mode == AudioBookSleepMode.off) return;
    _reset();
    onChanged?.call();
  }

  void _expire() {
    _reset();
    onChanged?.call();
    onExpired();
  }

  void _reset() {
    _timer?.cancel();
    _timer = null;
    _deadline = null;
    _mode = AudioBookSleepMode.off;
  }

  void dispose() {
    _timer?.cancel();
    _timer = null;
  }
}
