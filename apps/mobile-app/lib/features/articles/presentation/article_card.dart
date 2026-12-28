import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_frame.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';

/// "VĂN HÓA · 20/12/2026"
class ArticleMeta extends StatelessWidget {
  const ArticleMeta(this.article, {super.key});
  final Article article;

  @override
  Widget build(BuildContext context) {
    final date = article.publishedAt?.toLocal();
    return Text(
      [
        (article.category.isEmpty ? 'Bài viết' : article.category)
            .toUpperCase(),
        if (date != null) DateFormat('dd/MM/yyyy').format(date),
      ].join(' · '),
      style: const TextStyle(
        fontSize: 13,
        fontWeight: FontWeight.w700,
        letterSpacing: 1.2,
        color: AppColors.brandBrown,
      ),
    );
  }
}

class ArticleCard extends StatelessWidget {
  const ArticleCard({super.key, required this.article});
  final Article article;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: 16),
    child: Semantics(
      button: true,
      child: InkWell(
        onTap: () => context.push('/articles/${article.slug}'),
        child: HeritageFrame(
          level: HeritageFrameLevel.card,
          padding: const EdgeInsets.all(18),
          child: SizedBox(
            width: double.infinity,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                ArticleMeta(article),
                const SizedBox(height: 8),
                Text(
                  article.title,
                  style: Theme.of(context).textTheme.titleLarge,
                ),
                if (article.summary.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Text(
                    article.summary,
                    maxLines: 4,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: AppColors.textMuted),
                  ),
                ],
                const SizedBox(height: 12),
                const Text(
                  'Đọc bài →',
                  style: TextStyle(
                    color: AppColors.brandBrown,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    ),
  );
}
