import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';

/// A photo of an article, from its media file or from a public https address.
///
/// The address of a media file expires, so it is asked for when the photo is
/// shown and again on every retry.
class ArticlePhoto extends StatefulWidget {
  const ArticlePhoto({super.key, this.fileId, this.url, this.alt = ''})
    : assert((fileId == null) != (url == null));
  final String? fileId;
  final String? url;
  final String alt;
  @override
  State<ArticlePhoto> createState() => _ArticlePhotoState();
}

class _ArticlePhotoState extends State<ArticlePhoto>
    with AutomaticKeepAliveClientMixin {
  late Future<String> _url = _resolve();

  Future<String> _resolve() async =>
      widget.url ??
      await context.read<ArticlesRepository>().imageUrl(widget.fileId!);

  // A photo already on screen is not downloaded again while scrolling.
  @override
  bool get wantKeepAlive => true;

  @override
  Widget build(BuildContext context) {
    super.build(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: FutureBuilder<String>(
        future: _url,
        builder: (context, snapshot) {
          if (snapshot.connectionState != ConnectionState.done) {
            return const _PhotoBox(child: CircularProgressIndicator());
          }
          final url = snapshot.data;
          if (url == null) return _failed();
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Image(
                // Sample articles use photos bundled with the app.
                image: url.startsWith('assets/')
                    ? AssetImage(url)
                    : NetworkImage(url) as ImageProvider,
                fit: BoxFit.fitWidth,
                semanticLabel: widget.alt.isEmpty ? null : widget.alt,
                excludeFromSemantics: widget.alt.isEmpty,
                errorBuilder: (_, _, _) => _failed(),
                loadingBuilder: (_, child, progress) => progress == null
                    ? child
                    : const _PhotoBox(child: CircularProgressIndicator()),
              ),
              if (widget.alt.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: ExcludeSemantics(
                    child: Text(
                      widget.alt,
                      style: const TextStyle(
                        fontSize: 13,
                        color: AppColors.textMuted,
                      ),
                    ),
                  ),
                ),
            ],
          );
        },
      ),
    );
  }

  Widget _failed() => _PhotoBox(
    child: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          widget.alt.isEmpty ? 'Chưa thể tải ảnh.' : widget.alt,
          textAlign: TextAlign.center,
        ),
        TextButton(
          onPressed: () => setState(() {
            _url = _resolve();
          }),
          child: const Text('Tải lại ảnh'),
        ),
      ],
    ),
  );
}

class _PhotoBox extends StatelessWidget {
  const _PhotoBox({required this.child});
  final Widget child;
  @override
  Widget build(BuildContext context) => Container(
    constraints: const BoxConstraints(minHeight: 180),
    width: double.infinity,
    padding: const EdgeInsets.all(16),
    color: AppColors.muted,
    alignment: Alignment.center,
    child: child,
  );
}
